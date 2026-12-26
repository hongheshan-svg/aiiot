// What the live suite needs around the app: the server's surroundings (from
// tool/live.sh), simulated toys and expected failures.

import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:aiiot_app/core/api/api.dart';
import 'package:flutter_test/flutter_test.dart';

String env(String name) =>
    Platform.environment[name] ??
    (throw StateError('$name is not set: run this through tool/live.sh'));

/// An [ApiException] with [code].
Matcher throwsCode(ErrorCode code) =>
    throwsA(isA<ApiException>().having((e) => e.code, 'code', code.toJson()));

/// A check that fails because of a known fault of the server or the contract.
/// The suite fails when it starts to pass, so that the mark is removed.
Future<void> expectedFailure(
  String reason,
  Future<void> Function() check,
) async {
  try {
    await check();
  } on TestFailure {
    printOnFailure('expected failure: $reason');
    stdout.writeln('  EXPECTED FAILURE: $reason');
    return;
  } on ApiException catch (error) {
    stdout.writeln('  EXPECTED FAILURE: $reason [${error.code}]');
    return;
  }
  fail('Passed although expected to fail: $reason');
}

/// Waits until [probe] answers something.
Future<T> eventually<T>(
  FutureOr<T?> Function() probe, {
  Duration timeout = const Duration(seconds: 30),
  String what = 'the condition',
}) async {
  final end = DateTime.now().add(timeout);
  for (;;) {
    final value = await probe();
    if (value != null) return value;
    if (DateTime.now().isAfter(end)) fail('Timed out waiting for $what');
    await Future<void>.delayed(const Duration(milliseconds: 200));
  }
}

/// One run of `aiiot-sim`. It checks in, shows an activation code while it has
/// no owner, then talks [turns] times and stays connected.
class Toy {
  Toy._(this._process);

  static final _running = <Toy>[];

  final Process _process;
  final log = StringBuffer();
  int? _exit;

  static Future<Toy> start({
    required String product,
    required String mac,
    int turns = 1,
    String? wakeWord,
  }) async {
    final directory = env('AIIOT_LIVE_DIR');
    final process = await Process.start('$directory/aiiot-sim', [
      '--ota-url',
      '${env('AIIOT_LIVE_BASE_URL')}/d/$product/xiaozhi/ota/',
      '--mac',
      mac,
      '--lang',
      'zh-CN',
      '--turns',
      '$turns',
      '--expect',
      turns == 0 ? '' : 'stt,llm,tts,audio',
      // Wakes with this word, sending its sound, before the first turn.
      if (wakeWord != null) ...['--wake-word', wakeWord],
      '--linger',
      '10m',
    ]);
    // For live.sh to stop it, should this test die.
    File(
      '$directory/pids',
    ).writeAsStringSync('${process.pid}\n', mode: FileMode.append, flush: true);
    final toy = Toy._(process);
    for (final stream in [process.stdout, process.stderr]) {
      stream.transform(utf8.decoder).listen(toy.log.write);
    }
    unawaited(process.exitCode.then((code) => toy._exit = code));
    _running.add(toy);
    return toy;
  }

  T? _watch<T>(T? value) {
    if (value == null && _exit != null) {
      fail('The toy stopped with $_exit:\n$log');
    }
    return value;
  }

  Future<String> activationCode() => eventually(
    () => _watch(
      RegExp(r'activation code: (\d{6})').firstMatch('$log')?.group(1),
    ),
    what: 'an activation code',
  );

  /// Once the toy has been through its turns.
  Future<void> talked([int turns = 1]) => eventually<bool>(
    () => _watch(
      RegExp(r'turn \d+: sent').allMatches('$log').length >= turns
          ? true
          : null,
    ),
    what: 'the conversation of the toy:\n$log',
  );

  Future<void> stop() async {
    _process.kill();
    await _process.exitCode;
    _running.remove(this);
  }

  static Future<void> stopAll() async {
    for (final toy in [..._running]) {
      await toy.stop();
    }
  }
}
