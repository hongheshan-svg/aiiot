import 'dart:async';

import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'audio_engine.dart';

enum ClipStatus { idle, loading, playing }

/// What the one player of the app is doing.
@immutable
class ClipState {
  const ClipState({this.id, this.status = ClipStatus.idle, this.progress = 0});

  /// The clip being loaded or played; null when idle.
  final String? id;
  final ClipStatus status;

  /// From 0 to 1.
  final double progress;
}

/// Plays short clips such as voice samples and recordings, one at a time:
/// starting one stops the other. Playback ends when nothing watches the player
/// any more (the page was left) and when the app goes to the background.
class ClipPlayer extends Notifier<ClipState> {
  AudioEngine? _engine;
  StreamSubscription<double>? _progress;

  /// Tells a finished or failed playback whether it is still the current one.
  int _run = 0;

  @override
  ClipState build() {
    final lifecycle = AppLifecycleListener(onHide: () => unawaited(stop()));
    ref.onDispose(() {
      _run++;
      lifecycle.dispose();
      unawaited(_progress?.cancel());
      unawaited(_engine?.dispose());
      _engine = null;
    });
    return const ClipState();
  }

  /// Stops the clip with [id] if it is the current one, else plays [source].
  /// [id] identifies the clip, as a signed address may change.
  ///
  /// Returns false when it could not be played.
  Future<bool> toggle(String id, Uri source) async {
    if (state.id == id) {
      await stop();
      return true;
    }
    final run = ++_run;
    state = ClipState(id: id, status: ClipStatus.loading);
    try {
      final engine = _engine ??= ref.read(audioEngineProvider)();
      // Not awaited: nothing depends on it having finished.
      unawaited(_progress?.cancel());
      _progress = engine.progress.listen((value) {
        if (run != _run || !ref.mounted) return;
        if (state.status != ClipStatus.playing) return;
        state = ClipState(id: id, status: ClipStatus.playing, progress: value);
      });
      await engine.load(source);
      // Stopped or replaced while loading.
      if (run != _run || !ref.mounted) return true;
      state = ClipState(id: id, status: ClipStatus.playing);
      await engine.play();
    } on Object catch (error) {
      // Stopping or replacing a loading clip also throws; that is no failure.
      if (run != _run || !ref.mounted) return true;
      debugPrint('Could not play the clip: $error');
      state = const ClipState();
      return false;
    }
    if (run == _run && ref.mounted) state = const ClipState();
    return true;
  }

  Future<void> stop() async {
    _run++;
    if (!ref.mounted) return;
    state = const ClipState();
    try {
      await _engine?.stop();
    } on Object catch (error) {
      debugPrint('Could not stop the clip: $error');
    }
  }
}

final clipPlayerProvider = NotifierProvider.autoDispose<ClipPlayer, ClipState>(
  ClipPlayer.new,
);
