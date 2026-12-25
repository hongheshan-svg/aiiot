import 'dart:io';

import 'package:flutter/foundation.dart';

import 'recording.dart';
import 'recording_source.dart';

const _prefix = 'aiiot-recording-';

/// Android plays a data address, so the recording stays in memory. Apple's
/// player cannot, so there it is written to the app's temporary directory and
/// removed by [RecordingSource.dispose].
RecordingSource openRecordingSource(Recording recording) {
  if (defaultTargetPlatform != TargetPlatform.iOS &&
      defaultTargetPlatform != TargetPlatform.macOS) {
    return _Source(
      Uri.dataFromBytes(recording.wav, mimeType: 'audio/wav'),
      null,
    );
  }
  _removeLeftovers();
  final directory = Directory.systemTemp.createTempSync(_prefix);
  final file = File('${directory.path}/take.wav')
    ..writeAsBytesSync(recording.wav);
  return _Source(file.uri, directory);
}

/// What an earlier run could not delete, having been killed.
void _removeLeftovers() {
  try {
    for (final entry in Directory.systemTemp.listSync()) {
      final name = entry.uri.pathSegments.lastWhere((part) => part.isNotEmpty);
      if (entry is Directory && name.startsWith(_prefix)) {
        entry.deleteSync(recursive: true);
      }
    }
  } on FileSystemException catch (error) {
    debugPrint('Could not clear old recordings: ${error.osError?.errorCode}');
  }
}

class _Source implements RecordingSource {
  _Source(this.uri, this._directory);

  @override
  final Uri uri;
  Directory? _directory;

  @override
  void dispose() {
    try {
      _directory?.deleteSync(recursive: true);
    } on FileSystemException catch (error) {
      debugPrint('Could not delete a recording: ${error.osError?.errorCode}');
    }
    _directory = null;
  }
}
