import 'dart:math';
import 'dart:typed_data';

/// A voice sample made in code: two seconds of a soft tone at [hertz], as a WAV
/// data address.
String fakeSample(int hertz) {
  const rate = 8000;
  const count = rate * 2;
  final data = ByteData(44 + count * 2);
  void ascii(int offset, String text) {
    for (var i = 0; i < text.length; i++) {
      data.setUint8(offset + i, text.codeUnitAt(i));
    }
  }

  ascii(0, 'RIFF');
  data.setUint32(4, 36 + count * 2, Endian.little);
  ascii(8, 'WAVEfmt ');
  data.setUint32(16, 16, Endian.little);
  data.setUint16(20, 1, Endian.little); // PCM
  data.setUint16(22, 1, Endian.little); // mono
  data.setUint32(24, rate, Endian.little);
  data.setUint32(28, rate * 2, Endian.little);
  data.setUint16(32, 2, Endian.little);
  data.setUint16(34, 16, Endian.little);
  ascii(36, 'data');
  data.setUint32(40, count * 2, Endian.little);
  for (var i = 0; i < count; i++) {
    // Four syllable-like swells.
    final swell = sin(pi * (i % (count ~/ 4)) / (count ~/ 4));
    final value = sin(2 * pi * hertz * i / rate) * swell * 6000;
    data.setInt16(44 + i * 2, value.round(), Endian.little);
  }
  return Uri.dataFromBytes(
    data.buffer.asUint8List(),
    mimeType: 'audio/wav',
  ).toString();
}

/// An address whose content is not audio.
final fakeBrokenSample = Uri.dataFromBytes(const [
  0,
  1,
  2,
  3,
], mimeType: 'audio/wav').toString();
