import 'dart:async';
import 'dart:convert';

import 'package:aiiot_app/core/api/api.dart';
import 'package:aiiot_app/core/fake/fake_backend.dart';
import 'package:aiiot_app/core/preferences/app_preferences.dart';
import 'package:aiiot_app/core/push/push_gateway.dart';
import 'package:aiiot_app/core/push/push_target.dart';
import 'package:aiiot_app/core/push/time_zones.dart';
import 'package:aiiot_app/core/routing/app_paths.dart';
import 'package:aiiot_app/features/auth/data/auth_service.dart';
import 'package:aiiot_app/features/devices/devices_paths.dart';
import 'package:aiiot_app/features/push/data/push_providers.dart';
import 'package:aiiot_app/features/push/data/push_registrar.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import '../../support/actions.dart';
import '../../support/harness.dart';
import '../../support/http_stub.dart';

const _pump = 'pump';
const _critical = '0193f9a0-0e00-7000-8000-000000000001';
const _past = '0193f9a0-0e00-7000-8000-000000000003';

FakePushGateway _granted({PushData? launch}) => FakePushGateway(
  permission: PushPermission.granted,
  token: 'token-1',
  launch: launch,
);

/// The meter with the critical alarm and the past one.
String _meter(Harness app) => app.backend.accounts.values
    .singleWhere((a) => a.user.phone == FakeBackend.plantPhone)
    .alarms
    .firstWhere((alarm) => alarm.id == _critical)
    .deviceId;

Map<String, Object?> _push(String? device, String? alarm) => {
  'kind': 'alarm',
  'device_id': ?device,
  'alarm_id': ?alarm,
};

Future<Harness> _plant(WidgetTester tester, {FakePushGateway? push}) async {
  final app = Harness(push: push);
  await app.signIn(phone: FakeBackend.plantPhone);
  await app.pumpApp(tester);
  return app;
}

void main() {
  group('the data of a push', () {
    test('leads only where its ids are sound', () {
      expect(PushTarget.parse(_push(_pump, _critical))!.deviceId, _pump);
      expect(PushTarget.parse({'kind': 'alarm_summary'})!.deviceId, isNull);
      for (final data in <Map<String, Object?>>[
        {},
        {'kind': 'open_url', 'device_id': _pump},
        _push('../profile', null),
        _push('a/b', null),
        _push(_pump, 'x?y=1'),
        {'kind': 'alarm', 'device_id': 3},
      ]) {
        expect(PushTarget.parse(data), isNull, reason: '$data');
      }
    });

    test('an offset stands in for an unknown zone', () {
      expect(offsetZone(const Duration(hours: 8)), 'Etc/GMT-8');
      expect(offsetZone(const Duration(hours: -5)), 'Etc/GMT+5');
      expect(offsetZone(const Duration(minutes: 330)), 'UTC');
    });
  });

  group('registration', () {
    testWidgets('after sign-in, on a new token and language', (tester) async {
      final push = _granted();
      final app = Harness(push: push);
      await app.pumpApp(tester);
      expect(app.backend.phones, isEmpty);

      await app.signIn();
      await tester.pumpAndSettle();
      final id = app.backend.phones.keys.single;
      expect(id, matches(RegExp(r'^[A-Za-z0-9._-]{8,64}$')));
      var phone = app.backend.phones[id]!.phone;
      expect(
        (phone.token, phone.locale, phone.timezone),
        ('token-1', 'zh-CN', 'Asia/Shanghai'),
      );

      push.rotate('token-2');
      await tester.pumpAndSettle();
      phone = app.backend.phones[id]!.phone;
      expect(phone.token, 'token-2');
      expect(
        await app.container.read(pushRegistrarProvider).installationId(),
        id,
      );
    });

    testWidgets('not without a token', (tester) async {
      final app = await _plant(tester);
      expect(app.backend.phones, isEmpty);
    });

    testWidgets('sign-out removes the phone', (tester) async {
      final app = await _plant(tester, push: _granted());
      expect(app.backend.phones, hasLength(1));
      await app.container.read(authServiceProvider).signOut();
      await tester.pumpAndSettle();
      expect(app.backend.phones, isEmpty);
      expect(app.session.current, isNull);
    });

    testWidgets('sign-out does not wait for a silent server', (tester) async {
      final app = await _plant(tester, push: _granted());
      final held = Completer<void>();
      app.server.hold = held.future;
      var done = false;
      unawaited(
        app.container
            .read(authServiceProvider)
            .signOut()
            .whenComplete(() => done = true),
      );
      await tester.pump(const Duration(seconds: 4));
      expect(app.session.current, isNull);
      app.server.hold = null;
      held.complete();
      await tester.pumpAndSettle();
      expect(done, isTrue);
    });

    test('over HTTP: the paths and bodies of the contract', () async {
      final stub = HttpStub(
        (request) =>
            request.path.startsWith('/me/push/phones') &&
                request.method == 'PUT'
            ? jsonBody({
                'installation_id': 'installation-1',
                'platform': 'ios',
                'channel': 'apns',
                'locale': 'zh-CN',
                'timezone': 'UTC',
                'last_seen_at': '2026-12-27T00:00:00Z',
              })
            : request.path == '/me/push/preferences'
            ? jsonBody({
                'enabled': true,
                'min_severity': 'warning',
                'quiet_hours': {
                  'enabled': true,
                  'start': '22:00',
                  'end': '08:00',
                },
                'timezone': null,
                'muted_device_ids': <String>[],
              })
            : jsonBody(null, status: 204),
      );
      final app = Harness(http: stub);
      await app.signIn();
      final repository = app.container.read(pushRepositoryProvider);
      await repository.register(
        'installation-1',
        const PushPhoneRegistration$Request(
          platform: PushPhoneRegistrationPlatform.ios,
          channel: PushPhoneRegistrationChannel.apns,
          token: 't',
          locale: 'zh-CN',
          timezone: 'UTC',
        ),
      );
      await repository.setMuted('d1', muted: true);
      await repository.setMuted('d1', muted: false);
      await repository.unregister('installation-1');
      final read = await repository.update(
        const PushPreferencesUpdate(
          quietHours: PushPreferencesUpdateQuietHours(start: '23:00'),
          timezone: '',
        ),
      );
      expect(read.minSeverity, PushPreferencesMinSeverity.warning);
      expect(
        [for (final r in stub.requests) '${r.method} ${r.path}'],
        [
          'PUT /me/push/phones/installation-1',
          'PUT /devices/d1/push-mute',
          'DELETE /devices/d1/push-mute',
          'DELETE /me/push/phones/installation-1',
          'PATCH /me/push/preferences',
        ],
      );
      expect(stub.authorizations, everyElement(startsWith('Bearer ')));
      expect(jsonDecode(stub.requests.last.data as String), {
        'quiet_hours': {'start': '23:00'},
        'timezone': '',
      });
    });
  });

  group('asking for permission', () {
    testWidgets('once, at the first device with alarms, explained first', (
      tester,
    ) async {
      final push = FakePushGateway();
      final app = await _plant(tester, push: push);
      expect(find.text('开启告警通知？'), findsOneWidget);
      expect(push.asked, 0);
      await tap(tester, confirm('继续'));
      expect(push.asked, 1);
      expect(app.backend.phones, hasLength(1));
      await app.goTo(tester, AppPaths.profile);
      await app.goTo(tester, AppPaths.devices);
      expect(find.byType(Dialog), findsNothing);
    });

    testWidgets('not for products without alarms', (tester) async {
      final app = Harness(push: FakePushGateway());
      await app.signIn();
      await app.pumpApp(tester);
      expect(find.byType(Dialog), findsNothing);
      await app.goTo(tester, AppPaths.profile);
      expect(find.byKey(const Key('profile.notifications')), findsNothing);
    });
  });

  group('settings', () {
    testWidgets('change what is pushed', (tester) async {
      final app = await _plant(tester, push: _granted());
      await app.goTo(tester, AppPaths.profile);
      await tap(tester, find.byKey(const Key('profile.notifications')));
      expect(app.location, AppPaths.notifications);
      PushPreferences saved() => app.backend.accounts.values
          .singleWhere((a) => a.user.phone == FakeBackend.plantPhone)
          .push;

      await tap(tester, find.byKey(const ValueKey('segment.critical')));
      expect(saved().minSeverity, PushPreferencesMinSeverity.critical);
      expect(find.textContaining('严重告警在夜间'), findsOneWidget);
      await tap(tester, find.byKey(const Key('push.timeZone')));
      await tap(tester, find.byKey(const ValueKey('push.zone.Europe/Berlin')));
      expect(saved().timezone, 'Europe/Berlin');
      expect(app.location, AppPaths.notifications);
      await tap(tester, find.byKey(const Key('push.timeZone')));
      await tap(tester, find.byKey(const ValueKey('push.zone.')));
      expect(saved().timezone, isNull);
      await tap(tester, find.byKey(const Key('push.quiet')));
      expect(saved().quietHours.enabled, isFalse);
      await tap(tester, find.byKey(const Key('push.enabled')));
      expect(saved().enabled, isFalse);
    });

    testWidgets('a refusal leads to the system settings', (tester) async {
      final push = FakePushGateway(permission: PushPermission.denied);
      final app = await _plant(tester, push: push);
      await app.goTo(tester, AppPaths.notifications);
      await tap(tester, find.text('去系统设置'));
      expect(push.settingsOpened, 1);
    });

    testWidgets('mute a device and take it back', (tester) async {
      final app = await _plant(tester, push: _granted());
      final meter = _meter(app);
      await app.goTo(tester, DevicesPaths.info(meter));
      await tap(tester, find.byKey(const Key('info.mute')));
      await app.goTo(tester, AppPaths.notifications);
      expect(find.text('1 号水泵电表'), findsOneWidget);
      await tap(tester, find.byKey(ValueKey('push.unmute.$meter')));
      expect(find.text('1 号水泵电表'), findsNothing);
    });

    testWidgets('no mute switch for a product without alarms', (tester) async {
      final app = Harness();
      await app.signIn();
      await app.pumpApp(tester);
      final toy = app.backend.accounts.values
          .singleWhere((a) => a.user.phone == FakeBackend.demoPhone)
          .devices
          .first;
      await app.goTo(tester, DevicesPaths.info(toy.detail.id));
      expect(find.byKey(const Key('info.mute')), findsNothing);
    });
  });

  group('a tapped push', () {
    Finder highlighted(String id) => find.descendant(
      of: find.byKey(const Key('alarm.highlighted')),
      matching: find.byKey(ValueKey('alarm.$id')),
    );

    testWidgets('opens its alarm, a past one too', (tester) async {
      final push = _granted();
      final app = await _plant(tester, push: push);
      final meter = _meter(app);
      push.tap(_push(meter, _critical));
      await tester.pumpAndSettle();
      expect(app.location, AppPaths.deviceAlarms(meter, alarm: _critical));
      expect(highlighted(_critical), findsOneWidget);

      push.tap(_push(meter, _past));
      await tester.pumpAndSettle();
      expect(highlighted(_past), findsOneWidget);
    });

    testWidgets('from a cold start', (tester) async {
      final app = await _plant(
        tester,
        push: _granted(launch: {'kind': 'alarm_summary'}),
      );
      expect(app.location, AppPaths.alarms);
    });

    testWidgets('says when the alarm or the device is gone', (tester) async {
      final push = _granted();
      final app = await _plant(tester, push: push);
      push.tap(_push(_meter(app), 'nothing'));
      await tester.pumpAndSettle();
      expect(find.text('这条告警已经不在了'), findsOneWidget);
      await expireMessages(tester);

      push.tap(_push('nothing', _critical));
      await tester.pumpAndSettle();
      expect(app.location, AppPaths.devices);
      expect(find.text('这台设备已经不在你的账号里'), findsOneWidget);
      await expireMessages(tester);
    });

    testWidgets('goes nowhere else', (tester) async {
      final push = _granted();
      final app = await _plant(tester, push: push);
      push.tap({'kind': 'alarm', 'device_id': '../../profile'});
      await tester.pumpAndSettle();
      expect(app.location, AppPaths.devices);
    });

    testWidgets('waits for the same account to sign in, once', (tester) async {
      final push = _granted();
      final app = await _plant(tester, push: push);
      final meter = _meter(app);
      await app.container.read(authServiceProvider).signOut();
      await tester.pumpAndSettle();
      push.tap(_push(meter, _critical));
      await tester.pumpAndSettle();
      expect(app.location, AppPaths.login);

      await app.signIn(phone: FakeBackend.plantPhone);
      await tester.pumpAndSettle();
      expect(app.location, AppPaths.deviceAlarms(meter, alarm: _critical));

      await app.container.read(authServiceProvider).signOut();
      await tester.pumpAndSettle();
      await app.signIn(phone: FakeBackend.plantPhone);
      await tester.pumpAndSettle();
      expect(app.location, AppPaths.devices);
    });

    testWidgets('is dropped for another account', (tester) async {
      final push = _granted();
      final app = await _plant(tester, push: push);
      final meter = _meter(app);
      await app.container.read(authServiceProvider).signOut();
      await tester.pumpAndSettle();
      push.tap(_push(meter, _critical));
      await app.signIn();
      await tester.pumpAndSettle();
      expect(app.location, AppPaths.devices);
    });
  });

  testWidgets('a build without a push service says so', (tester) async {
    final app = Harness(push: const UnavailablePushGateway());
    await app.signIn(phone: FakeBackend.plantPhone);
    await app.pumpApp(tester);
    expect(find.byType(Dialog), findsNothing);
    expect(app.backend.phones, isEmpty);
    await app.goTo(tester, AppPaths.notifications);
    expect(find.text('此版本的应用还不能接收通知'), findsOneWidget);
    await tap(tester, find.byKey(const ValueKey('segment.critical')));
    await tap(tester, find.byKey(const Key('push.quiet')));
    await tap(tester, find.byKey(const Key('push.enabled')));
    await tap(tester, find.byKey(const Key('push.enabled')));
    expect(find.byType(Dialog), findsNothing);
    final saved = app.backend.accounts.values
        .singleWhere((a) => a.user.phone == FakeBackend.plantPhone)
        .push;
    expect(
      (saved.minSeverity, saved.quietHours.enabled, saved.enabled),
      (PushPreferencesMinSeverity.critical, false, true),
    );
    await app.goTo(tester, DevicesPaths.info(_meter(app)));
    await tap(tester, find.byKey(const Key('info.mute')));
    await app.container.read(authServiceProvider).signOut();
    await tester.pumpAndSettle();
    expect(app.session.current, isNull);
  });

  testWidgets('a push in front shows a banner that leads there', (
    tester,
  ) async {
    final push = _granted();
    final app = await _plant(tester, push: push);
    final meter = _meter(app);
    push.deliver(_push(meter, _critical));
    await tester.pump();
    await tester.pumpAndSettle();
    expect(find.text('收到新告警'), findsOneWidget);
    await tap(tester, find.byKey(const Key('push.banner.open')));
    expect(app.location, AppPaths.deviceAlarms(meter, alarm: _critical));
    expect(find.text('收到新告警'), findsNothing);

    push.deliver({'kind': 'alarm_group'});
    await tester.pumpAndSettle();
    await tester.pump(const Duration(seconds: 9));
    expect(find.text('多台设备发生告警'), findsNothing);
  });

  testWidgets('large text, dark and English fit', (tester) async {
    tester.platformDispatcher.textScaleFactorTestValue = 2;
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
    final push = _granted();
    final app = Harness(push: push, locale: const Locale('en'));
    await app.signIn(phone: FakeBackend.plantPhone);
    await app.container
        .read(appPreferencesProvider.notifier)
        .setThemeMode(ThemeMode.dark);
    await app.pumpApp(tester, at: AppPaths.notifications);
    tester.view.physicalSize = const Size(320 * 3, 640 * 3);
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
    push.deliver({'kind': 'alarm_repeat'});
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
    await tester.pump(const Duration(seconds: 9));
    await app.goTo(tester, DevicesPaths.info(_meter(app)));
    expect(tester.takeException(), isNull);
  });
}
