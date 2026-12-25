import 'dart:async';
import 'dart:typed_data';

import 'package:flutter/foundation.dart';

import 'recorder_engine.dart';
import 'recording.dart';

enum RecorderPhase { idle, starting, recording, finishing, recorded }

/// Why a recording did not start or was thrown away.
enum RecorderProblem { permissionDenied, interrupted, tooLong, unavailable }

/// One recording at a time, held in memory: start, finish or discard.
///
/// Whatever goes wrong drops what was recorded; there is no resuming.
class RecorderController extends ChangeNotifier {
  RecorderController({
    required RecorderEngine Function() engine,
    required this.min,
    required this.max,
    required this.onProblem,
  }) : _makeEngine = engine;

  final RecorderEngine Function() _makeEngine;
  final Duration min;
  final Duration max;
  final void Function(RecorderProblem problem) onProblem;

  /// How long the microphone may stay silent of data before it counts as
  /// unusable.
  static const _startTimeout = Duration(seconds: 5);

  RecorderEngine? _engine;
  StreamSubscription<Uint8List>? _data;
  StreamSubscription<void>? _interruptions;
  Timer? _watchdog;
  Completer<void>? _ended;
  final _pcm = BytesBuilder();

  /// Tells a late answer or chunk whether it is still wanted.
  int _run = 0;
  bool _disposed = false;

  RecorderPhase _phase = RecorderPhase.idle;
  RecorderPhase get phase => _phase;

  /// From 0 to 1.
  double get level => _level;
  double _level = 0;

  Duration get elapsed => pcmLength(_pcm.length);

  bool get longEnough => elapsed >= min;

  /// Set in [RecorderPhase.recorded].
  Recording? get recording => _recording;
  Recording? _recording;

  /// The system refused the microphone the last time it was asked for.
  bool get permissionRefused => _refused;
  bool _refused = false;

  /// Asks for the microphone, then records. Does nothing while busy.
  Future<void> start() async {
    if (_phase != RecorderPhase.idle) return;
    final run = ++_run;
    _set(RecorderPhase.starting);
    try {
      final engine = _engine ??= _makeEngine();
      final granted = await engine.requestPermission();
      if (run != _run) return;
      _refused = !granted;
      if (!granted) return _fail(RecorderProblem.permissionDenied);
      final stream = await engine.start(recordingSampleRate);
      if (run != _run) {
        // Given up while starting.
        unawaited(stream.drain<void>().catchError((_) {}));
        await engine.stop();
        return;
      }
      final ended = _ended = Completer<void>();
      _data = stream.listen(
        (chunk) => _add(run, chunk),
        onError: (Object _) => _lost(run),
        onDone: () {
          if (!ended.isCompleted) ended.complete();
          _lost(run);
        },
      );
      _interruptions = engine.interruptions.listen((_) {
        if (run == _run) interrupt();
      });
      _watchdog = Timer(_startTimeout, () {
        if (run == _run) _fail(RecorderProblem.unavailable);
      });
      _set(RecorderPhase.recording);
    } on Object catch (error) {
      debugPrint('Could not record: ${error.runtimeType}');
      if (run == _run) _fail(RecorderProblem.unavailable);
    }
  }

  void _add(int run, Uint8List chunk) {
    // Chunks still arriving while finishing belong to the recording.
    if (run != _run ||
        (_phase != RecorderPhase.recording &&
            _phase != RecorderPhase.finishing)) {
      return;
    }
    _watchdog?.cancel();
    _pcm.add(chunk);
    _level = pcmLevel(chunk);
    if (elapsed > max) {
      if (_phase == RecorderPhase.recording) {
        return _fail(RecorderProblem.tooLong);
      }
    }
    notifyListeners();
  }

  /// The stream stopped though nobody stopped it.
  void _lost(int run) {
    if (run == _run && _phase == RecorderPhase.recording) {
      _fail(RecorderProblem.unavailable);
    }
  }

  /// Ends the recording and keeps it. Only when it is [longEnough].
  Future<void> finish() async {
    if (_phase != RecorderPhase.recording || !longEnough) return;
    final run = _run;
    _set(RecorderPhase.finishing);
    try {
      await _engine?.stop();
      await _ended?.future.timeout(const Duration(seconds: 2));
    } on Object catch (error) {
      // What has arrived is kept.
      debugPrint('Could not stop recording cleanly: ${error.runtimeType}');
    }
    if (run != _run) return;
    final pcm = _pcm.toBytes();
    final limit = max.inMicroseconds * recordingSampleRate * 2 ~/ 1000000;
    _recording = Recording.fromPcm(
      pcm.length > limit ? Uint8List.sublistView(pcm, 0, limit) : pcm,
    );
    _release();
    _set(RecorderPhase.recorded);
  }

  /// Throws away whatever there is.
  void discard() {
    if (_disposed) return;
    final running =
        _phase == RecorderPhase.recording || _phase == RecorderPhase.finishing;
    _run++;
    _release();
    _pcm.clear();
    _recording = null;
    _level = 0;
    if (running) unawaited(_stopQuietly());
    _set(RecorderPhase.idle);
  }

  /// Drops a recording that is under way and says why.
  void interrupt() {
    if (_phase != RecorderPhase.recording &&
        _phase != RecorderPhase.starting &&
        _phase != RecorderPhase.finishing) {
      return;
    }
    _fail(RecorderProblem.interrupted);
  }

  void _fail(RecorderProblem problem) {
    discard();
    onProblem(problem);
  }

  Future<void> _stopQuietly() async {
    try {
      await _engine?.stop();
    } on Object catch (error) {
      debugPrint('Could not stop recording: ${error.runtimeType}');
    }
  }

  void _release() {
    _watchdog?.cancel();
    // Not awaited: nothing depends on it having finished.
    unawaited(_data?.cancel());
    unawaited(_interruptions?.cancel());
    _data = null;
    _interruptions = null;
  }

  void _set(RecorderPhase phase) {
    _phase = phase;
    if (!_disposed) notifyListeners();
  }

  @override
  void dispose() {
    discard();
    _disposed = true;
    final engine = _engine;
    _engine = null;
    if (engine != null) {
      unawaited(
        engine.dispose().catchError((Object error) {
          debugPrint('Could not close the recorder: ${error.runtimeType}');
        }),
      );
    }
    super.dispose();
  }
}
