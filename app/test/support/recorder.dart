import 'dart:async';
import 'dart:typed_data';

import 'package:aiiot_app/core/audio/audio_engine.dart';
import 'package:aiiot_app/core/recorder/recorder_engine.dart';
import 'package:aiiot_app/core/recorder/recording.dart';
import 'package:aiiot_app/core/recorder/recording_source.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';

import '../features/agents/support.dart';

/// A microphone that records what the test says.
class FakeMicrophone implements RecorderEngine {
  bool grant = true;
  bool failToStart = false;
  // Closed by [stop].
  // ignore: close_sinks
  StreamController<Uint8List>? _data;
  // Lives as long as the fake.
  // ignore: close_sinks
  final _interruptions = StreamController<void>.broadcast();
  int permissionRequests = 0;
  int sampleRate = 0;
  int disposals = 0;

  bool get recording => _data != null;

  @override
  Future<bool> requestPermission() async {
    permissionRequests++;
    return grant;
  }

  @override
  Future<Stream<Uint8List>> start(int sampleRate) async {
    if (failToStart) throw StateError('busy');
    this.sampleRate = sampleRate;
    return (_data = StreamController()).stream;
  }

  @override
  Stream<void> get interruptions => _interruptions.stream;

  /// The system takes the microphone away.
  void interrupt() => _interruptions.add(null);

  /// Delivers [length] of a loud square wave.
  void speak(Duration length) {
    final samples = recordingSampleRate * length.inMilliseconds ~/ 1000;
    final data = ByteData(samples * 2);
    for (var i = 0; i < samples; i++) {
      data.setInt16(i * 2, i.isEven ? 8000 : -8000, Endian.little);
    }
    _data!.add(data.buffer.asUint8List());
  }

  @override
  Future<void> stop() async {
    final data = _data;
    _data = null;
    // Not awaited: nobody may be listening.
    unawaited(data?.close());
  }

  @override
  Future<void> dispose() async => disposals++;
}

class FakeRecordingSource implements RecordingSource {
  FakeRecordingSource(this.recording);

  final Recording recording;
  bool disposed = false;

  @override
  Uri get uri => Uri.parse('data:audio/wav;base64,');

  @override
  void dispose() => disposed = true;
}

/// The overrides of a test that records, and what they record into.
class RecordingKit {
  final microphone = FakeMicrophone();
  final player = FakeAudioEngine();
  final List<FakeRecordingSource> sources = [];
  int settingsOpened = 0;

  List<Override> get overrides => [
    recorderEngineProvider.overrideWithValue(() => microphone),
    openAppSettingsProvider.overrideWithValue(() async => settingsOpened++),
    recordingSourceProvider.overrideWithValue((recording) {
      final source = FakeRecordingSource(recording);
      sources.add(source);
      return source;
    }),
    audioEngineProvider.overrideWithValue(() => player),
  ];

  /// Records [seconds] into the running recording and shows it.
  Future<void> speak(WidgetTester tester, int seconds) async {
    microphone.speak(Duration(seconds: seconds));
    await tester.pumpAndSettle();
  }
}
