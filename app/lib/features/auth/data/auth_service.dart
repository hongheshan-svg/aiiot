import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/api/api.dart';
import '../../../core/session/session_store.dart';
import '../../push/data/push_registrar.dart';
import '../domain/auth_repository.dart';
import 'auth_repository_provider.dart';

/// Signs users in and out. The router follows [SessionStore], so callers do not
/// navigate.
class AuthService {
  const AuthService(this._repository, this._store, {this.beforeSignOut});

  final AuthRepository _repository;
  final SessionStore _store;

  /// What needs the session to clean up. Must not throw or hang.
  final Future<void> Function()? beforeSignOut;

  Future<void> loginWithSms({required String phone, required String code}) =>
      _start(_repository.loginWithSms(phone: phone, code: code));

  Future<void> loginWithEmail({
    required String email,
    required String password,
  }) => _start(_repository.loginWithEmail(email: email, password: password));

  Future<void> registerWithEmail({
    required String email,
    required String password,
    required String nickname,
  }) => _start(
    _repository.registerWithEmail(
      email: email,
      password: password,
      nickname: nickname,
    ),
  );

  /// Always succeeds on the device. When the server cannot be reached the
  /// refresh token stays valid there until it expires.
  Future<void> signOut() async {
    if (_store.current == null) return;
    await beforeSignOut?.call();
    // It may have refreshed the token, or found the session over.
    final session = _store.current;
    if (session == null) return;
    await _store.end(SessionEnd.signedOut);
    try {
      await _repository.logout(session.refreshToken);
    } on ApiException catch (error) {
      debugPrint('Could not revoke the refresh token: $error');
    }
  }

  Future<void> _start(Future<TokenPair> request) async =>
      _store.save(Session.fromTokens(await request));
}

final authServiceProvider = Provider<AuthService>(
  (ref) => AuthService(
    ref.watch(authRepositoryProvider),
    ref.watch(sessionStoreProvider),
    beforeSignOut: () => ref.read(pushRegistrarProvider).leave(),
  ),
);
