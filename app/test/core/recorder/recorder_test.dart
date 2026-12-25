import 'dart:io';

import 'package:aiiot_app/core/fake/fake_recordings.dart';
import 'package:aiiot_app/core/recorder/recorder_controller.dart';
import 'package:aiiot_app/core/recorder/recording.dart';
import 'package:aiiot_app/core/recorder/recording_source_io.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter_test/flutter_test.dart';

import '../../support/recorder.dart';

void main() {
  test('a recording is a 16 kHz mono 16-bit WAV file', () {
    final recording = Recording.fromPcm(Uint8List(32000 * 3));
    expect(recording.length, const Duration(seconds: 3));
    final header = ByteData.sublistView(recording.wav);
    expect(String.fromCharCodes(recording.wav, 0, 4), 'RIFF');
    expect(header.getUint16(20, Endian.little), 1);
    expect(header.getUint16(22, Endian.little), 1);
    expect(header.getUint32(24, Endian.little), 16000);
    expect(header.getUint16(34, Endian.little), 16);
    expect(header.getUint32(40, Endian.little), 96000);
    // What the fake server accepts is what the contract describes.
    checkRecording(
      recording.wav,
      min: const Duration(seconds: 2),
      max: const Duration(seconds: 10),
      maxBytes: 2000000,
    );
  });

  test('the level follows the loudness', () {
    expect(pcmLevel(Uint8List(640)), 0);
    final loud = ByteData(4)
      ..setInt16(0, 30000, Endian.little)
      ..setInt16(2, -30000, Endian.little);
    expect(pcmLevel(loud.buffer.asUint8List()), 1);
  });

  group('controller', () {
    late FakeMicrophone microphone;
    late List<RecorderProblem> problems;
    late RecorderController recorder;

    setUp(() {
      microphone = FakeMicrophone();
      problems = [];
      recorder = RecorderController(
        engine: () => microphone,
        min: const Duration(seconds: 2),
        max: const Duration(seconds: 10),
        onProblem: problems.add,
      );
    });
    tearDown(() => recorder.dispose());

    Future<void> speak(int seconds) async {
      microphone.speak(Duration(seconds: seconds));
      await pumpEventQueue();
    }

    test('records, and keeps only what is long enough', () async {
      await recorder.start();
      expect(microphone.sampleRate, 16000);
      await speak(1);
      await recorder.finish();
      expect(recorder.phase, RecorderPhase.recording);
      await speak(2);
      await recorder.finish();
      expect(recorder.phase, RecorderPhase.recorded);
      expect(recorder.recording!.length, const Duration(seconds: 3));
      expect(microphone.recording, isFalse);
    });

    test('going over the maximum drops the take', () async {
      await recorder.start();
      await speak(11);
      expect(problems, [RecorderProblem.tooLong]);
      expect(recorder.phase, RecorderPhase.idle);
      expect(recorder.elapsed, Duration.zero);
      expect(microphone.recording, isFalse);
    });

    test('an interruption drops the take', () async {
      await recorder.start();
      await speak(3);
      microphone.interrupt();
      await pumpEventQueue();
      expect(problems, [RecorderProblem.interrupted]);
      expect(recorder.phase, RecorderPhase.idle);
    });

    test('a refusal and a busy microphone are told apart', () async {
      microphone.grant = false;
      await recorder.start();
      expect(recorder.permissionRefused, isTrue);
      microphone
        ..grant = true
        ..failToStart = true;
      await recorder.start();
      expect(recorder.permissionRefused, isFalse);
      expect(problems, [
        RecorderProblem.permissionDenied,
        RecorderProblem.unavailable,
      ]);
    });
  });

  test('on Apple devices the playback file is removed again', () {
    debugDefaultTargetPlatformOverride = TargetPlatform.iOS;
    addTearDown(() => debugDefaultTargetPlatformOverride = null);
    final recording = Recording.fromPcm(Uint8List(3200));
    final container = openRecordingSource(recording);
    final file = File.fromUri(container.uri);
    expect(file.readAsBytesSync(), recording.wav);
    container.dispose();
    expect(file.existsSync(), isFalse);
    expect(file.parent.existsSync(), isFalse);
  });

  test('elsewhere the recording is played from memory', () {
    debugDefaultTargetPlatformOverride = TargetPlatform.android;
    addTearDown(() => debugDefaultTargetPlatformOverride = null);
    final source = openRecordingSource(Recording.fromPcm(Uint8List(3200)));
    expect(source.uri.scheme, 'data');
  });
}
