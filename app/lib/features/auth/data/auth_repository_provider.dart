import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/api/api_providers.dart';
import '../domain/auth_repository.dart';
import 'fake_auth_repository.dart';
import 'http_auth_repository.dart';

final authRepositoryProvider = Provider<AuthRepository>(
  (ref) => selectBackend(
    ref,
    fake: FakeAuthRepository.new,
    http: HttpAuthRepository.new,
  ),
);
