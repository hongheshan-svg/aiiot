import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'recording.dart';
import 'recording_source_web.dart'
    if (dart.library.io) 'recording_source_io.dart';

/// An address the audio player can play a recording from. Call [dispose] when
/// the recording is dropped.
abstract interface class RecordingSource {
  Uri get uri;

  void dispose();
}

final recordingSourceProvider =
    Provider<RecordingSource Function(Recording recording)>(
      (ref) => openRecordingSource,
    );
