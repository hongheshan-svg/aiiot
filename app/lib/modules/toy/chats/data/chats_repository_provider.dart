import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../../core/api/api_providers.dart';
import '../../../../core/session/session_store.dart';
import '../domain/chats_repository.dart';
import 'fake_chats_repository.dart';
import 'http_chats_repository.dart';

final chatsRepositoryProvider = Provider<ChatsRepository>((ref) {
  // Another user must not see what was loaded for this one.
  ref.watch(currentUserIdProvider);
  return selectBackend(
    ref,
    fake: FakeChatsRepository.new,
    http: HttpChatsRepository.new,
  );
});
