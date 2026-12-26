// Pushes of alarms, end to end but for the push services. Run with
// tool/live_push.sh. The whole app runs headless against the real server.

import 'dart:convert';
import 'dart:io';

import 'package:aiiot_app/app/app.dart';
import 'package:aiiot_app/app/modules.dart';
import 'package:aiiot_app/core/api/api.dart';
import 'package:aiiot_app/core/brand/brand_config.dart';
import 'package:aiiot_app/core/brand/brand_controller.dart';
import 'package:aiiot_app/core/config/app_config.dart';
import 'package:aiiot_app/core/consent/consent_store.dart';
import 'package:aiiot_app/core/preferences/app_preferences.dart';
import 'package:aiiot_app/core/push/push_gateway.dart';
import 'package:aiiot_app/core/push/time_zones.dart';
import 'package:aiiot_app/core/storage/key_value_store.dart';
import 'package:aiiot_app/features/auth/data/auth_service.dart';
import 'package:aiiot_app/features/devices/data/devices_repository_provider.dart';
import 'package:aiiot_app/features/push/data/push_providers.dart';
import 'package:aiiot_app/features/push/data/push_registrar.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import 'support.dart';

class _Zones implements TimeZones {
  @override
  Future<String> current() async => 'Asia/Shanghai';

  @override
  Future<List<String>> all() async => const ['Asia/Shanghai'];
}

void main() {
  // Real time and a real network.
  LiveTestWidgetsFlutterBinding.ensureInitialized().framePolicy =
      LiveTestWidgetsFlutterBindingFramePolicy.fullyLive;

  testWidgets('a meter raises an alarm and its push opens it', (tester) async {
    // The test binding answers every request itself; this one is to get out.
    HttpOverrides.global = null;
    const brand = BrandConfig(
      name: 'live',
      primaryColor: Color(0xFF1F7A6C),
      themeMode: ThemeMode.light,
      features: {BrandFeature.emailLogin},
    );
    final push = FakePushGateway(permission: PushPermission.granted);
    final plain = MemoryKeyValueStore();
    final app = ProviderContainer(
      overrides: [
        modulesOverride(),
        appConfigProvider.overrideWithValue(
          AppConfig(
            backend: Backend.http,
            apiBaseUrl: env('AIIOT_LIVE_BASE_URL'),
            appKey: env('AIIOT_LIVE_APP_KEY'),
          ),
        ),
        pushGatewayProvider.overrideWithValue(push),
        timeZonesProvider.overrideWithValue(_Zones()),
        secureStoreProvider.overrideWithValue(MemoryKeyValueStore()),
        plainStoreProvider.overrideWithValue(plain),
        consentStoreProvider.overrideWith(
          (ref) => ConsentStore(plain, accepted: termsVersionOf(brand)),
        ),
        platformLocaleProvider.overrideWithValue(const Locale('zh', 'CN')),
        initialBrandProvider.overrideWithValue(brand),
      ],
      retry: (_, _) => null,
    );
    addTearDown(app.dispose);

    Future<void> until(String what, Future<bool> Function() done) async {
      final end = DateTime.now().add(const Duration(seconds: 30));
      while (!await done()) {
        if (DateTime.now().isAfter(end)) fail('Timed out waiting for $what');
        await tester.pump(const Duration(milliseconds: 200));
      }
    }

    Future<int> phones() async {
      final result = await Process.run('sqlite3', [
        '${env('AIIOT_LIVE_DIR')}/data/aiiot.db',
        'select count(*) from push_phones',
      ]);
      expect(result.exitCode, 0, reason: '${result.stderr}');
      return int.parse('${result.stdout}'.trim());
    }

    await tester.pumpWidget(
      UncontrolledProviderScope(container: app, child: const AiiotApp()),
    );
    await app
        .read(authServiceProvider)
        .registerWithEmail(
          email: 'push@example.com',
          password: 'live-suite-password',
          nickname: 'Plant',
        );
    await until('the phone on the server', () async => await phones() == 1);

    final repository = app.read(pushRepositoryProvider);
    expect((await repository.preferences()).enabled, isTrue);
    final changed = await repository.update(
      const PushPreferencesUpdate(
        minSeverity: PushPreferencesUpdateMinSeverity.warning,
        quietHours: PushPreferencesUpdateQuietHours(start: '23:00'),
        timezone: 'Europe/Berlin',
      ),
    );
    expect(changed.minSeverity, PushPreferencesMinSeverity.warning);
    expect(
      (changed.quietHours.start, changed.quietHours.end),
      ('23:00', '08:00'),
    );
    expect(changed.timezone, 'Europe/Berlin');
    expect(
      (await repository.update(const PushPreferencesUpdate(timezone: '')))
          .timezone,
      isNull,
    );

    final gateway = await app
        .read(devicesRepositoryProvider)
        .bind(activationCode: env('AIIOT_LIVE_GATEWAY_CODE'));

    final file = File('${env('AIIOT_LIVE_DIR')}/data/dev-push.jsonl');
    await until(
      'the push in the demo file',
      () async => file.existsSync() && file.readAsStringSync().contains('\n'),
    );
    final sent =
        jsonDecode(file.readAsLinesSync().first) as Map<String, Object?>;
    final data = sent['data']! as Map<String, Object?>;
    stdout.writeln('  the server wrote: ${jsonEncode(sent)}');
    expect(data['kind'], 'alarm');

    push.tap(data);
    await until(
      'the alarm to be pointed out',
      () async => find
          .descendant(
            of: find.byKey(const Key('alarm.highlighted')),
            matching: find.byKey(ValueKey('alarm.${data['alarm_id']}')),
          )
          .evaluate()
          .isNotEmpty,
    );

    final device = data['device_id']! as String;
    await repository.setMuted(device, muted: true);
    expect((await repository.preferences()).mutedDeviceIds, [device]);
    await repository.setMuted(device, muted: false);
    expect((await repository.preferences()).mutedDeviceIds, isEmpty);
    expect(gateway.id, isNotEmpty);

    // The app's own removal first, then signing out as a whole.
    await app.read(pushRegistrarProvider).leave();
    expect(await phones(), 0);
    await app.read(authServiceProvider).signOut();
    await tester.pumpAndSettle();
    expect(await phones(), 0);
  });
}
