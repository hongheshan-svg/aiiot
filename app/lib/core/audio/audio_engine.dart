import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:just_audio/just_audio.dart';

/// The platform's audio output, one clip at a time. Tests replace it.
abstract interface class AudioEngine {
  /// Gets [source] ready, replacing the previous clip. Throws when it cannot be
  /// loaded.
  Future<void> load(Uri source);

  /// Plays the loaded clip. Completes when it has ended or was stopped, and
  /// throws when playing fails.
  Future<void> play();

  Future<void> stop();

  /// From 0 to 1 while a clip of known length plays.
  Stream<double> get progress;

  Future<void> dispose();
}

/// [AudioEngine] over `just_audio`, which covers Android, iOS and web.
class JustAudioEngine implements AudioEngine {
  final _player = AudioPlayer();

  /// How long a clip may take to load before it counts as failed.
  static const _loadTimeout = Duration(seconds: 15);

  @override
  Future<void> load(Uri source) async {
    await _player.stop();
    await _player.setAudioSource(AudioSource.uri(source)).timeout(_loadTimeout);
  }

  @override
  Future<void> play() async {
    // Errors after loading arrive on their own stream, not from play().
    final failed = Completer<void>();
    final errors = _player.errorStream.listen((error) {
      if (!failed.isCompleted) failed.completeError(error);
    });
    try {
      await Future.any([_player.play(), failed.future]);
    } finally {
      await errors.cancel();
    }
    // Rewinds after the end. Not after being replaced or stopped: stopping then
    // would cut off the next clip.
    if (_player.processingState == ProcessingState.completed) {
      await _player.stop();
    }
  }

  @override
  Future<void> stop() => _player.stop();

  @override
  Stream<double> get progress => _player.positionStream.map((position) {
    final length = _player.duration?.inMilliseconds ?? 0;
    return length <= 0 ? 0 : (position.inMilliseconds / length).clamp(0, 1);
  });

  @override
  Future<void> dispose() => _player.dispose();
}

/// Makes the engine of a player, when something is first played.
final audioEngineProvider = Provider<AudioEngine Function()>(
  (ref) => JustAudioEngine.new,
);
