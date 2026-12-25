import 'dart:typed_data';

import '../api/generated/app_api.dart';
import '../errors/api_exception.dart';

/// Refuses what the server refuses about an uploaded recording: its format,
/// size and length.
void checkRecording(
  Uint8List wav, {
  required Duration min,
  required Duration max,
  required int maxBytes,
}) {
  if (wav.length > maxBytes) {
    throw ApiException.known(ErrorCode.uploadTooLarge, 413);
  }
  String ascii(int start) => String.fromCharCodes(wav, start, start + 4);
  Never unsupported() =>
      throw ApiException.known(ErrorCode.uploadUnsupportedType, 415);
  if (wav.length < 44 || ascii(0) != 'RIFF' || ascii(8) != 'WAVE') {
    unsupported();
  }
  final header = ByteData.sublistView(wav, 0, 44);
  final rate = header.getUint32(24, Endian.little);
  if (header.getUint16(20, Endian.little) != 1 ||
      header.getUint16(22, Endian.little) != 1 ||
      header.getUint16(34, Endian.little) != 16 ||
      rate < 16000 ||
      rate > 48000) {
    unsupported();
  }
  final length = Duration(
    microseconds: (wav.length - 44) * 1000000 ~/ (rate * 2),
  );
  if (length < min) throw ApiException.known(ErrorCode.audioTooShort, 422);
  if (length > max) throw ApiException.known(ErrorCode.audioTooLong, 422);
}
