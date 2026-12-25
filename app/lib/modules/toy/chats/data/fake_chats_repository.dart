import '../../../../core/api/api.dart';
import '../../../../core/fake/fake_client.dart';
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
  Future<ChatSession> session(String sessionId) => _client.call(
    (backend, account) => account.sessions.firstWhere(
      (session) => session.id == sessionId,
      orElse: () => throw _notFound,
    ),
  );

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
        final session = account.sessions
            .where((session) => session.id == sessionId)
            .firstOrNull;
        if (session == null) throw _notFound;
        if (account.device(session.deviceId).detail.bindingRole !=
            BindingRole.owner) {
          throw ApiException.known(ErrorCode.deviceOwnerRequired, 403);
        }
        account.messages.remove(sessionId);
        account.sessions.removeWhere((session) => session.id == sessionId);
      });
}
