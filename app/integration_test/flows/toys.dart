// Adding toys, the page of one, controlling it, conversations, removing it.

import 'package:aiiot_app/app/router.dart';
import 'package:aiiot_app/core/api/api.dart';
import 'package:aiiot_app/core/errors/error_messages.dart';
import 'package:aiiot_app/core/modules/device_strings.dart';
import 'package:aiiot_app/core/routing/app_paths.dart';
import 'package:aiiot_app/core/widgets/cards.dart';
import 'package:aiiot_app/core/widgets/controls.dart';
import 'package:aiiot_app/core/widgets/message_view.dart';
import 'package:aiiot_app/features/devices/data/devices_repository_provider.dart';
import 'package:aiiot_app/modules/toy/chats/data/chats_repository_provider.dart';
import 'package:aiiot_app/modules/toy/members/members_strings.dart';
import 'package:aiiot_app/modules/toy/toy_paths.dart';
import 'package:aiiot_app/modules/toy/toy_strings.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import '../support/robot.dart';

const openMac = '02:00:00:00:00:11';
const closedMac = '02:00:00:00:00:12';
const volumeTool = 'self.audio_speaker.set_volume';
const toyName = '小满的熊';

/// The two toys, once they are added.
class Toys {
  /// Of the product that lets control pass over an unencrypted link.
  String open = '';

  /// Of the one that does not.
  String closed = '';
}

/// The code a toy shows while it has no owner.
Future<String> _code(Robot r, String mac) => r.until(
  'the activation code of the toy',
  () async => (await r.helper.toy(mac))['code'] as String?,
);

Future<void> _talked(Robot r, String mac) => r.until(
  'the conversation of the toy',
  () async => ((await r.helper.toy(mac))['turns'] as int? ?? 0) >= 1,
);

Future<List<Device>> _devices(Robot r) async =>
    (await r.app.read(devicesRepositoryProvider).list()).items;

Future<void> openToy(Robot r, String id) async {
  r.app.read(routerProvider).go(AppPaths.devices);
  await r.settle();
  await r.tapKey('device.$id');
  await r.at(AppPaths.device(id));
  await r.see(byKey('detail.conversations'));
}

Future<void> addingToys(Robot r, Toys toys) async {
  await r.flow('add a toy: a wrong code, then the right one', () async {
    await r.helper.startToy('open', openMac);
    await r.tapKey('devices.add');
    await r.at(AppPaths.bindDevice);
    await r.shot('bind-any-code-empty');
    // With no device yet, the toy's guide is one of the ways in.
    await r.tapKey('bind.guide.ai_toy');
    await r.shot('bind-turn-on');
    await r.tapKey('bind.next');
    await r.shot('bind-wifi');
    await r.tapKey('bind.toCode');
    // Back walks through the steps.
    await r.back();
    await r.see(byKey('bind.toCode'));
    await r.tapKey('bind.toCode');
    final code = await _code(r, openMac);
    await r.type('bind.code', code == '000000' ? '111111' : '000000');
    await r.shot('bind-code-keyboard');
    r.expectVisible(byKey('bind.submit'), 'the button that adds the toy');
    await r.tapKey('bind.submit');
    await r.until('the refusal', () => r.formError != null);
    expect(r.formError, ToyStrings.of(r.context).codeInvalid);
    await r.shot('bind-wrong-code');
    await r.type('bind.code', code);
    await r.type('bind.name', '小熊');
    await r.closeKeyboard();
    await r.tapKey('bind.submit');
    await r.see(byKey('bind.done'));
    await r.shot('bind-done');
    await r.tapKey('bind.done');
    final device = (await _devices(r)).single;
    expect(device.name, '小熊');
    toys.open = device.id;
    await r.at(AppPaths.device(device.id));
    await r.back();
    await r.at(AppPaths.devices);
    await r.see(byKey('device.${device.id}'));

    await r.helper.startToy('closed', closedMac);
    await r.tapKey('devices.add');
    await r.tapKey('bind.alreadyOnline');
    await r.type('bind.code', await _code(r, closedMac));
    await r.type('bind.name', '封闭玩具');
    await r.closeKeyboard();
    await r.tapKey('bind.submit');
    await r.tapKey('bind.done');
    toys.closed = (await _devices(r)).firstWhere((d) => d.id != toys.open).id;
    await r.at(AppPaths.device(toys.closed));
    await r.back();
    await r.at(AppPaths.devices);
    await r.see(byKey('device.${toys.closed}'));
    await _talked(r, openMac);
    await _talked(r, closedMac);
    await r.shot('home-two-toys');
  });
}

Finder _inRow(String property, Finder matching) =>
    find.descendant(of: byKey('property.$property'), matching: matching);

double? _slider(Robot r, String property) =>
    r.tester.widget<AppSlider>(_inRow(property, find.byType(AppSlider))).value;

/// Taps the track of a property's slider at [fraction] of its width.
Future<void> _setSlider(Robot r, String property, double fraction) async {
  final slider = _inRow(property, find.byType(Slider));
  await r.reveal(slider);
  final rect = r.tester.getRect(slider);
  await r.tester.tapAt(
    Offset(rect.left + rect.width * fraction, rect.center.dy),
  );
  await r.pump();
}

/// Drags the page down, as a parent does to reload it.
Future<void> _pull(Robot r) async {
  await r.tester.fling(
    find.byType(ListView).hitTestable().first,
    const Offset(0, 500),
    1200,
  );
  await r.pump(500);
  await r.until(
    'the reload to finish',
    () => find.byType(RefreshProgressIndicator).evaluate().isEmpty,
  );
}

/// The volume values the simulated toy was told to set.
Future<List<int>> _volumesTold(Robot r, String mac) async => [
  for (final call in (await r.helper.toy(mac))['calls'] as List)
    if ((call as Map)['name'] == volumeTool)
      (call['arguments'] as Map)['volume'] as int,
];

Future<void> usingToys(Robot r, Toys toys) async {
  await r.flow('device page: online, rename', () async {
    await openToy(r, toys.open);
    final strings = _words(r.context);
    await r.seeText(strings.online);
    // Reported by the toy's tools.
    await r.until('the volume of the toy', () => _slider(r, 'volume') == 70);
    expect(find.textContaining('90%'), findsWidgets);
    await r.shot('device');
    // Named by the server in the language of the app.
    final detail = await r.app.read(devicesRepositoryProvider).get(toys.open);
    expect(detail.properties.map((p) => p.name), isNot(contains('volume')));
    await r.tester.drag(
      find.byType(ListView).hitTestable().first,
      const Offset(0, -600),
    );
    await r.settle();
    await r.shot('device-lower');
    await r.tapKey('more');
    await r.see(byKey('detail.deviceInfo'));
    await r.shot('device-menu');
    await r.tapKey('detail.deviceInfo');
    await r.see(byKey('info.name'));
    await r.shot('device-info');
    await r.type('info.name', toyName);
    await r.shot('device-info-keyboard');
    await r.closeKeyboard();
    await r.tapKey('info.save');
    await r.until(
      'the new name on the server',
      () async =>
          (await r.app.read(devicesRepositoryProvider).get(toys.open)).name ==
          toyName,
    );
    await r.back();
    await r.at(AppPaths.device(toys.open));
    await r.seeText(toyName);
    await r.back();
    await r.at(AppPaths.devices);
    await r.see(find.widgetWithText(AppCard, toyName));
  });

  await r.flow('a volume change arrives at the toy', () async {
    await openToy(r, toys.open);
    await r.until('the volume', () => _slider(r, 'volume') != null);
    final before = _slider(r, 'volume');
    await _setSlider(r, 'volume', 0.25);
    final asked = await r.until<double>('the slider to move', () {
      final value = _slider(r, 'volume');
      return value != before ? value : null;
    });
    await r.until(
      'the toy to be told ${asked.round()}',
      () async => (await _volumesTold(r, openMac)).contains(asked.round()),
    );
    await r.until('the answer', () async {
      final shadow = await r.app
          .read(devicesRepositoryProvider)
          .shadow(toys.open);
      return shadow.reported['volume'] == asked.round() &&
          !shadow.desired.containsKey('volume');
    });
    await r.settle();
    final strings = _words(r.context);
    expect(_slider(r, 'volume'), asked);
    for (final note in [
      strings.sending,
      strings.waitingToConfirm,
      strings.notApplied,
    ]) {
      expect(_inRow('volume', find.text(note)), findsNothing);
    }
    await r.shot('device-volume-set');
  });

  await r.flow('a change the link forbids is shown as not applied', () async {
    await openToy(r, toys.closed);
    final strings = _words(r.context);
    // Reading is refused too, so no value is known.
    expect(_slider(r, 'volume'), isNull);
    await _setSlider(r, 'volume', 0.5);
    final refused = strings.failure('link_not_encrypted');
    await r.see(_inRow('volume', find.text(refused)));
    expect(_slider(r, 'volume'), isNull, reason: 'a false success');
    expect(_inRow('volume', find.text(strings.sending)), findsNothing);
    expect(find.byType(CircularProgressIndicator), findsNothing);
    expect(await _volumesTold(r, closedMac), isEmpty);
    await r.shot('device-refused');

    await r.tapKey('detail.services');
    await r.at(AppPaths.deviceServices(toys.closed));
    await r.see(byKey('service.$volumeTool'));
    await r.shot('services');
    await r.tapKey('service.$volumeTool');
    await r.type('service.argument.volume', '55');
    await r.shot('service-form-keyboard');
    await r.tapKey('service.run');
    final error = ApiException(
      ErrorCode.deviceServiceFailed.toJson(),
      detail: '(link_not_encrypted)',
    );
    await r.see(
      // A toy says it in its own words.
      find.text(strings.errorText(error) ?? errorMessage(r.context, error)),
      what: 'why the call was refused',
    );
    await r.shot('service-refused');
    await r.until(
      'the spinner to stop',
      () => find.byType(CircularProgressIndicator).evaluate().isEmpty,
    );
    expect(await _volumesTold(r, closedMac), isEmpty);
    await r.back();
    await r.at(AppPaths.device(toys.closed));
  });

  await r.flow('a toy that is offline', () async {
    await openToy(r, toys.closed);
    await r.helper.stopToy(closedMac);
    await r.until(
      'the server to see the toy gone',
      () async =>
          !(await r.app.read(devicesRepositoryProvider).get(toys.closed))
              .online,
    );
    await _pull(r);
    final strings = _words(r.context);
    await r.seeText(strings.offline);
    await _setSlider(r, 'volume', 0.6);
    await r.see(_inRow('volume', find.text(strings.appliesLater)));
    expect(_slider(r, 'volume'), isNotNull);
    await r.shot('device-offline');
    await r.tapKey('detail.services');
    await r.see(byKey('service.$volumeTool'));
    expect(
      r.tester.widget<ListRow>(byKey('service.$volumeTool')).onTap,
      isNull,
    );
    await r.seeText(strings.servicesOffline);
    await r.shot('services-offline');
    await r.back();
    await r.at(AppPaths.device(toys.closed));
    await r.back();
    await r.at(AppPaths.devices);
    await r.shot('home-one-offline');
  });
}

Future<void> conversations(Robot r, Toys toys) async {
  await r.flow('conversations: list, messages, delete', () async {
    // It talks once more: a second conversation.
    await r.helper.startToy('open', openMac);
    await _talked(r, openMac);
    Future<List<ChatSession>> sessions() async =>
        (await r.app.read(chatsRepositoryProvider).sessions(toys.open)).items;
    final all = await r.until('two conversations', () async {
      final items = await sessions();
      return items.length >= 2 ? items : null;
    });
    final kept = all.last.id;
    await r.until(
      'its messages',
      () async =>
          (await r.app.read(chatsRepositoryProvider).messages(kept))
              .items
              .length >=
          2,
    );
    await openToy(r, toys.open);
    await r.tapKey('detail.conversations');
    await r.at(ToyPaths.sessions(toys.open));
    await r.see(byKey(kept));
    await r.shot('conversations');
    await r.tapKey(kept);
    await r.at(ToyPaths.sessionMessages(toys.open, kept));
    final messages = (await r.app.read(chatsRepositoryProvider).messages(kept))
        .items;
    for (final message in messages.where(
      (m) => m.role == ChatRole.user || m.role == ChatRole.assistant,
    )) {
      await r.see(byKey(message.id));
    }
    await r.shot('messages');
    await r.tapKey('session.delete');
    await r.see(byKey('dialog.confirm'));
    await r.shot('messages-delete');
    await r.tapKey('dialog.confirm');
    await r.at(ToyPaths.sessions(toys.open));
    await r.gone(byKey(kept));
    expect((await sessions()).map((s) => s.id), isNot(contains(kept)));
    await r.back();
    await r.at(AppPaths.device(toys.open));
  });
}

Future<void> notOffered(Robot r, Toys toys) async {
  await r.flow('firmware, while the server does not offer it', () async {
    await openToy(r, toys.open);
    final strings = _words(r.context);
    // Reloading must not call the page stale because of the firmware.
    await _pull(r);
    await r.settle();
    expect(find.byType(RetryBanner), findsNothing);
    await r.tapKey('detail.firmware');
    await r.at(AppPaths.deviceFirmware(toys.open));
    // The version the toy reported is still there to read.
    await r.seeText(strings.currentVersion);
    await r.shot('firmware');
    // Not built yet, as the contract says.
    await expectLater(
      r.app.read(devicesRepositoryProvider).firmware(toys.open),
      throwsA(
        isA<ApiException>().having(
          (e) => e.code,
          'code',
          ErrorCode.firmwareUnavailable.toJson(),
        ),
      ),
    );
    await r.back();
    await r.at(AppPaths.device(toys.open));
  });

  await r.flow('family members and voices, while switched off', () async {
    await openToy(r, toys.open);
    expect(byKey('detail.voiceLock'), findsNothing);
    r.app.read(routerProvider).go(AppPaths.devices);
    await r.settle();
    await r.tapKey('tab.${AppPaths.profile}');
    await r.see(byKey('profile.settings'));
    expect(byKey('profile.members'), findsNothing);
    expect(byKey('profile.voices'), findsNothing);
    // No entry leads here; the address still does.
    r.app.read(routerProvider).push<void>(ToyPaths.members).ignore();
    await r.at(ToyPaths.members);
    await r.seeText(MembersStrings.of(r.context).off);
    await r.shot('members-off');
    await r.back();
    await r.at(AppPaths.profile);
    await r.tapKey('tab.${AppPaths.devices}');
  });
}

Future<void> unbinding(Robot r, Toys toys) async {
  await r.flow('unbind with its confirmation, and bind again', () async {
    await openToy(r, toys.open);
    await r.tapKey('more');
    await r.tapKey('detail.deviceInfo');
    await r.tapKey('info.unbind');
    final text = _words(r.context).unbindOwner(toyName);
    await r.seeText(text);
    await r.shot('unbind-confirm');
    await r.tapKey('dialog.cancel');
    await r.gone(byKey('dialog.confirm'));
    await r.tapKey('info.unbind');
    await r.tapKey('dialog.confirm');
    await r.at(AppPaths.devices);
    await r.gone(byKey('device.${toys.open}'));
    await r.helper.stopToy(openMac);

    await r.helper.startToy('open', openMac, turns: 0);
    await r.tapKey('devices.add');
    await r.tapKey('bind.alreadyOnline');
    await r.type('bind.code', await _code(r, openMac));
    await r.closeKeyboard();
    await r.tapKey('bind.submit');
    await r.tapKey('bind.done');
    await r.at(AppPaths.device(toys.open));
    // The records went with the unbinding.
    await r.tapKey('detail.conversations');
    await r.at(ToyPaths.sessions(toys.open));
    await r.until(
      'the list',
      () => find.byType(CircularProgressIndicator).evaluate().isEmpty,
    );
    expect(
      (await r.app.read(chatsRepositoryProvider).sessions(toys.open)).items,
      isEmpty,
    );
    await r.shot('conversations-empty');
    await r.back();
    await r.back();
    await r.at(AppPaths.devices);
  });
}

/// The words of a toy's pages.
DeviceStrings _words(BuildContext context) =>
    Localizations.localeOf(context).languageCode == 'zh'
    ? const ToyDeviceStringsZh(DeviceWords(thing: '玩具', unbind: '解绑玩具'))
    : const ToyDeviceStringsEn(
        DeviceWords(thing: 'Toy', unbind: 'Remove this toy'),
      );
