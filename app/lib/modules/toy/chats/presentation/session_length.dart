import '../../../../core/api/api.dart';

/// Whole minutes, rounded up; null while the conversation goes on.
int? sessionMinutes(ChatSession session) {
  final end = session.endedAt;
  if (end == null) return null;
  return (end.difference(session.startedAt).inSeconds / 60).ceil();
}
