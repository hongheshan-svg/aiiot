// The wake word of a toy: its page, the sensitivity, the two consents, and
// what removal says about recordings. A member's view is not here: nothing in
// the server's API or commands makes someone a member of a device.

import 'package:aiiot_app/core/api/api.dart';
import 'package:aiiot_app/core/routing/app_paths.dart';
import 'package:aiiot_app/core/widgets/controls.dart';
import 'package:aiiot_app/features/devices/devices_paths.dart';
import 'package:aiiot_app/modules/toy/toy_paths.dart';
import 'package:aiiot_app/modules/toy/wake/data/wake_providers.dart';
import 'package:aiiot_app/modules/toy/wake/wake_strings.dart';
import 'package:flutter_test/flutter_test.dart';

import '../support/robot.dart';
import 'toys.dart';

const _word = '你好小伴';

Future<DeviceWakeWord> _wake(Robot r, String id) =>
    r.app.read(wakeRepositoryProvider).get(id);

Finder _switchIn(String card) =>
    find.descendant(of: byKey(card), matching: find.byType(AppSwitch));

bool _on(Robot r, String card) =>
    r.tester.widget<AppSwitch>(_switchIn(card)).value;

Future<void> _openPage(Robot r, String id) async {
  await openToy(r, id);
  await r.tapKey('detail.wakeWord');
  await r.at(ToyPaths.wake(id));
  await r.see(byKey('wake.phrase'));
}

/// Taps the switch, reads the form on the next page and agrees.
Future<void> _agree(Robot r, String id, String kind, {String? shot}) async {
  await r.tap(_switchIn('wake.$kind'));
  await r.at(ToyPaths.wakeConsent(id, kind));
  await r.see(find.textContaining('测试文案，非正式同意书'));
  if (shot != null) await r.shot(shot);
  await r.tapKey('wake.agree');
  await r.at(ToyPaths.wake(id));
  await r.until('the switch of $kind on', () => _on(r, 'wake.$kind'));
}

/// The toy wakes from standby, which sends the sound of the word.
Future<void> _wakeAndRecord(
  Robot r,
  String id,
  String product,
  String mac,
) async {
  final before = (await _wake(r, id)).recording.count;
  await r.helper.startToy(product, mac, wakeWord: _word);
  await r.until(
    'a recording of the wake-up',
    () async => (await _wake(r, id)).recording.count > before,
    timeout: const Duration(seconds: 60),
  );
}

Future<void> wakeWords(Robot r, Toys toys) async {
  await r.flow('wake word: the page and the sensitivity', () async {
    await openToy(r, toys.open);
    await r.reveal(byKey('detail.wakeWord'));
    await r.shot('wake-row');
    await r.tapKey('detail.wakeWord');
    await r.at(ToyPaths.wake(toys.open));
    await r.see(byKey('wake.phrase'));
    await r.shot('wake');
    await r.reveal(byKey('wake.notApplied'));
    await r.tapKey('wake.level.high');
    await r.until(
      'the level on the server',
      () async =>
          (await _wake(r, toys.open)).sensitivity ==
          DeviceWakeWordSensitivity.high,
    );
    await r.reveal(byKey('wake.useDefault'));
    await r.shot('wake-high');
    await r.tapKey('wake.useDefault');
    await r.until(
      'the default again',
      () async => (await _wake(r, toys.open)).chosen == null,
    );
    await r.back();
    await r.at(AppPaths.device(toys.open));
  });

  await r.flow('wake word: the cloud check, given and withdrawn', () async {
    await _openPage(r, toys.open);
    await r.reveal(_switchIn('wake.check'));
    expect(_on(r, 'wake.check'), isFalse);
    await r.shot('wake-check-off');
    await r.tap(_switchIn('wake.check'));
    await r.at(ToyPaths.wakeConsent(toys.open, 'check'));
    await r.tapKey('wake.decline');
    await r.at(ToyPaths.wake(toys.open));
    expect((await _wake(r, toys.open)).secondCheck.granted, isFalse);
    await _agree(r, toys.open, 'check', shot: 'wake-consent-check');
    final wake = await _wake(r, toys.open);
    expect(wake.secondCheck.granted, isTrue);
    expect(wake.recording.granted, isFalse);
    await r.shot('wake-check-on');
    await r.tap(_switchIn('wake.check'));
    await r.until(
      'the check withdrawn',
      () async => !(await _wake(r, toys.open)).secondCheck.granted,
    );
    await r.until('the switch off', () => !_on(r, 'wake.check'));
    await r.back();
    await r.at(AppPaths.device(toys.open));
  });

  await r.flow('wake word: recording, given and withdrawn', () async {
    await _openPage(r, toys.open);
    await r.reveal(_switchIn('wake.recording'));
    expect(_on(r, 'wake.recording'), isFalse);
    await _agree(r, toys.open, 'recording', shot: 'wake-consent-recording');
    expect((await _wake(r, toys.open)).secondCheck.granted, isFalse);
    await r.back();
    await r.at(AppPaths.device(toys.open));
    await _wakeAndRecord(r, toys.open, 'open', openMac);
    final count = (await _wake(r, toys.open)).recording.count;
    await _openPage(r, toys.open);
    final strings = WakeStrings.of(r.context);
    await r.reveal(find.text(strings.recordingCount('$count')));
    await r.shot('wake-recording-on');
    await r.tap(_switchIn('wake.recording'));
    await r.see(find.text(strings.recordingOff('$count')));
    await r.until('the recordings deleted', () async {
      final wake = await _wake(r, toys.open);
      return !wake.recording.granted && wake.recording.count == 0;
    });
    await r.back();
    await r.at(AppPaths.device(toys.open));
  });

  await r.flow('wake word: unbinding says the recordings go', () async {
    await _openPage(r, toys.open);
    await _agree(r, toys.open, 'recording');
    await r.back();
    await r.at(AppPaths.device(toys.open));
    await _wakeAndRecord(r, toys.open, 'open', openMac);
    final count = (await _wake(r, toys.open)).recording.count;
    await openToy(r, toys.open);
    // The toy's page reads the number again.
    await r.app.read(wakeProvider(toys.open).notifier).refresh();
    await r.tapKey('more');
    await r.tapKey('detail.deviceInfo');
    await r.at(DevicesPaths.info(toys.open));
    await r.tapKey('info.unbind');
    final note = WakeStrings.of(r.context).unbindRecordings('$count');
    await r.see(find.textContaining(note));
    await r.shot('wake-unbind-confirm');
    await r.tapKey('dialog.confirm');
    await r.at(AppPaths.devices);
    await r.gone(byKey('device.${toys.open}'));

    await r.helper.stopToy(openMac);
    await r.helper.startToy('open', openMac, turns: 0);
    await r.tapKey('devices.add');
    await r.tapKey('bind.alreadyOnline');
    await r.type(
      'bind.code',
      await r.until(
        'the activation code',
        () async => (await r.helper.toy(openMac))['code'] as String?,
      ),
    );
    await r.closeKeyboard();
    await r.tapKey('bind.submit');
    await r.tapKey('bind.done');
    await r.at(AppPaths.device(toys.open));
    final wake = await _wake(r, toys.open);
    expect(wake.recording.granted, isFalse);
    expect(wake.recording.count, 0);
    await r.back();
    await r.at(AppPaths.devices);
  });

  // Left standing for the deletion of the account, which removes it.
  await r.flow('wake word: a recording kept on the other toy', () async {
    await _openPage(r, toys.closed);
    // Its product has no cloud check.
    await r.reveal(_switchIn('wake.recording'));
    expect(byKey('wake.check'), findsNothing);
    await _agree(r, toys.closed, 'recording');
    await r.back();
    await r.at(AppPaths.device(toys.closed));
    await _wakeAndRecord(r, toys.closed, 'closed', closedMac);
    await r.back();
    await r.at(AppPaths.devices);
  });
}
