import 'recording.dart';
import 'recording_source.dart';

/// The recording as a data address: it stays in memory.
RecordingSource openRecordingSource(Recording recording) =>
    _DataSource(Uri.dataFromBytes(recording.wav, mimeType: 'audio/wav'));

class _DataSource implements RecordingSource {
  _DataSource(this.uri);

  @override
  final Uri uri;

  @override
  void dispose() {}
}
