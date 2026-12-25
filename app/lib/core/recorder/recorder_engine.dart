import 'dart:typed_data';

import 'package:app_settings/app_settings.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:record/record.dart';

/// The platform's microphone, for one recording at a time. Tests replace it.
abstract interface class RecorderEngine {
  /// Asks for the microphone if the system still lets the app ask.
  Future<bool> requestPermission();

  /// Starts recording 16-bit little-endian mono PCM at [sampleRate]. The stream
  /// ends after [stop].
  Future<Stream<Uint8List>> start(int sampleRate);

  /// Fires when the system takes the microphone away: a call, another app or a
  /// changed audio route.
  Stream<void> get interruptions;

  Future<void> stop();

  Future<void> dispose();
}

/// [RecorderEngine] over the `record` package. It records into a stream, so
/// nothing is written to a file.
class RecordPackageEngine implements RecorderEngine {
  final _recorder = AudioRecorder();

  @override
  Future<bool> requestPermission() => _recorder.hasPermission();

  @override
  Future<Stream<Uint8List>> start(int sampleRate) => _recorder.startStream(
    RecordConfig(
      encoder: AudioEncoder.pcm16bits,
      sampleRate: sampleRate,
      numChannels: 1,
      // A Bluetooth microphone would need a permission of its own.
      androidConfig: const AndroidRecordConfig(manageBluetooth: false),
    ),
  );

  @override
  Stream<void> get interruptions =>
      _recorder.onStateChanged().where((state) => state == RecordState.pause);

  @override
  Future<void> stop() async {
    await _recorder.stop();
  }

  @override
  Future<void> dispose() => _recorder.dispose();
}

/// Makes the engine of one page.
final recorderEngineProvider = Provider<RecorderEngine Function()>(
  (ref) => RecordPackageEngine.new,
);

/// Opens the system's settings of this app, where a refused microphone can be
/// allowed.
final openAppSettingsProvider = Provider<Future<void> Function()>(
  (ref) => AppSettings.openAppSettings,
);
