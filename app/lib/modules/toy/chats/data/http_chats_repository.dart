import '../../../../core/api/api.dart';
import '../../../../core/api/http_call.dart';
import '../domain/chats_repository.dart';

class HttpChatsRepository implements ChatsRepository {
  HttpChatsRepository(AppApi api) : _chats = api.chats;

  final ChatsClient _chats;

  @override
  Future<PageResult<ChatSession>> sessions(String deviceId, {String? cursor}) =>
      httpCall(() async {
        final page = await _chats.listDeviceSessions(
          deviceId: deviceId,
          cursor: cursor,
        );
        return PageResult(page.items, nextCursor: page.nextCursor);
      });

  @override
  Future<ChatSession> session(String sessionId) =>
      httpCall(() => _chats.getSession(sessionId: sessionId));

  @override
  Future<PageResult<ChatMessage>> messages(
    String sessionId, {
    String? cursor,
  }) => httpCall(() async {
    final page = await _chats.listSessionMessages(
      sessionId: sessionId,
      cursor: cursor,
    );
    return PageResult(page.items, nextCursor: page.nextCursor);
  });

  @override
  Future<void> deleteSession(String sessionId) =>
      httpCall(() => _chats.deleteSession(sessionId: sessionId));
}
