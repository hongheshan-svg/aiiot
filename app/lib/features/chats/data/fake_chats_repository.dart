import '../../../core/api/api.dart';
import '../../../core/fake/fake_client.dart';
import '../domain/chats_repository.dart';

class FakeChatsRepository implements ChatsRepository {
  const FakeChatsRepository(this._client);

  final FakeClient _client;

  static ApiException get _notFound =>
      ApiException.known(ErrorCode.chatSessionNotFound, 404);

  @override
  Future<PageResult<ChatSession>> sessions(String deviceId, {String? cursor}) =>
      _client.call((backend, account) {
        account.device(deviceId);
        return backend.page([
          for (final session in account.sessions)
            if (session.deviceId == deviceId) session,
        ], cursor: cursor);
      });

  @override
  Future<PageResult<ChatMessage>> messages(
    String sessionId, {
    String? cursor,
  }) => _client.call(
    (backend, account) => backend.page(
      account.messages[sessionId] ?? (throw _notFound),
      cursor: cursor,
    ),
  );

  @override
  Future<void> deleteSession(String sessionId) =>
      _client.call((backend, account) {
        if (account.messages.remove(sessionId) == null) throw _notFound;
        account.sessions.removeWhere((session) => session.id == sessionId);
      });
}
