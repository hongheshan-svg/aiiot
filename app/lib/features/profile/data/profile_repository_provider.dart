import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/api/api_providers.dart';
import '../../../core/session/session_store.dart';
import '../domain/profile_repository.dart';
import 'fake_profile_repository.dart';
import 'http_profile_repository.dart';

final profileRepositoryProvider = Provider<ProfileRepository>((ref) {
  // Another user must not see what was loaded for this one.
  ref.watch(currentUserIdProvider);
  return selectBackend(
    ref,
    fake: FakeProfileRepository.new,
    http: HttpProfileRepository.new,
  );
});
