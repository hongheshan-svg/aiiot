import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../../core/api/api_providers.dart';
import '../../../../core/session/session_store.dart';
import '../domain/agents_repository.dart';
import 'fake_agents_repository.dart';
import 'http_agents_repository.dart';

final agentsRepositoryProvider = Provider<AgentsRepository>((ref) {
  // Another user must not see what was loaded for this one.
  ref.watch(currentUserIdProvider);
  return selectBackend(
    ref,
    fake: FakeAgentsRepository.new,
    http: HttpAgentsRepository.new,
  );
});
