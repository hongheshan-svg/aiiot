import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../../core/api/api.dart';
import '../../../../core/paging/paged_notifier.dart';
import '../../../../features/devices/data/devices_repository_provider.dart';
import '../data/chats_repository_provider.dart';

/// The conversations of one toy, newest first.
class SessionsController extends PagedNotifier<ChatSession> {
  SessionsController(this.deviceId);

  final String deviceId;

  @override
  Future<Paged<ChatSession>> build() {
    ref.watch(chatsRepositoryProvider);
    return super.build();
  }

  @override
  Future<PageResult<ChatSession>> fetch(String? cursor) =>
      ref.read(chatsRepositoryProvider).sessions(deviceId, cursor: cursor);

  /// Drops a deleted conversation without waiting for a reload.
  void remove(String sessionId) {
    final current = state.value;
    if (current == null) return;
    state = AsyncData(
      Paged(
        items: [
          for (final session in current.items)
            if (session.id != sessionId) session,
        ],
        nextCursor: current.nextCursor,
      ),
    );
  }
}

final sessionsProvider = AsyncNotifierProvider.autoDispose
    .family<SessionsController, Paged<ChatSession>, String>(
      SessionsController.new,
    );

/// The messages of one conversation, oldest first.
class MessagesController extends PagedNotifier<ChatMessage> {
  MessagesController(this.sessionId);

  final String sessionId;

  @override
  Future<Paged<ChatMessage>> build() {
    ref.watch(chatsRepositoryProvider);
    return super.build();
  }

  @override
  Future<PageResult<ChatMessage>> fetch(String? cursor) =>
      ref.read(chatsRepositoryProvider).messages(sessionId, cursor: cursor);
}

final messagesProvider = AsyncNotifierProvider.autoDispose
    .family<MessagesController, Paged<ChatMessage>, String>(
      MessagesController.new,
    );

/// One conversation, for the head of its page.
final sessionProvider = FutureProvider.autoDispose.family<ChatSession, String>(
  (ref, id) => ref.watch(chatsRepositoryProvider).session(id),
);

/// Whether the user owns the toy, which deleting its conversations needs.
final ownsDeviceProvider = FutureProvider.autoDispose.family<bool, String>(
  (ref, deviceId) async =>
      (await ref.watch(devicesRepositoryProvider).get(deviceId)).bindingRole ==
      BindingRole.owner,
);
