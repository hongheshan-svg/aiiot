import 'dart:math';

import 'package:flutter/foundation.dart';

/// What recordings are made at. The contract accepts 16 to 48 kHz.
const recordingSampleRate = 16000;

/// Bytes of one second of 16-bit mono PCM.
const _bytesPerSecond = recordingSampleRate * 2;

/// A finished recording: a WAV file held in memory.
@immutable
class Recording {
  const Recording({required this.wav, required this.length});

  /// Puts the header of a 16-bit mono WAV file in front of [pcm].
  factory Recording.fromPcm(Uint8List pcm) {
    final samples = pcm.length - pcm.length % 2;
    final wav = Uint8List(44 + samples)..setRange(44, 44 + samples, pcm);
    final header = ByteData.sublistView(wav, 0, 44);
    void ascii(int offset, String text) =>
        wav.setRange(offset, offset + text.length, text.codeUnits);

    ascii(0, 'RIFF');
    header.setUint32(4, 36 + samples, Endian.little);
    ascii(8, 'WAVEfmt ');
    header.setUint32(16, 16, Endian.little);
    header.setUint16(20, 1, Endian.little); // PCM
    header.setUint16(22, 1, Endian.little); // mono
    header.setUint32(24, recordingSampleRate, Endian.little);
    header.setUint32(28, _bytesPerSecond, Endian.little);
    header.setUint16(32, 2, Endian.little);
    header.setUint16(34, 16, Endian.little);
    ascii(36, 'data');
    header.setUint32(40, samples, Endian.little);
    return Recording(wav: wav, length: pcmLength(samples));
  }

  final Uint8List wav;
  final Duration length;
}

/// How long [bytes] of recorded PCM last.
Duration pcmLength(int bytes) =>
    Duration(microseconds: bytes * 1000000 ~/ _bytesPerSecond);

/// The loudness of a chunk of PCM, from 0 (silence) to 1, on a scale of
/// decibels so that speech moves the bar visibly.
double pcmLevel(Uint8List pcm) {
  final count = pcm.length ~/ 2;
  if (count == 0) return 0;
  final data = ByteData.sublistView(pcm);
  var sum = 0.0;
  for (var i = 0; i < count; i++) {
    final sample = data.getInt16(i * 2, Endian.little) / 32768;
    sum += sample * sample;
  }
  if (sum == 0) return 0;
  final decibels = 10 * log(sum / count) / ln10;
  return ((decibels + 50) / 45).clamp(0, 1);
}
