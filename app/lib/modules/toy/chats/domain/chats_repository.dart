import '../../../../core/api/api.dart';

/// Conversation history. Every method throws [ApiException].
abstract interface class ChatsRepository {
  /// Newest first.
  Future<PageResult<ChatSession>> sessions(String deviceId, {String? cursor});

  Future<ChatSession> session(String sessionId);

  /// Oldest first.
  Future<PageResult<ChatMessage>> messages(String sessionId, {String? cursor});

  Future<void> deleteSession(String sessionId);
}
