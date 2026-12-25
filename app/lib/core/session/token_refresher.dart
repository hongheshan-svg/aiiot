import 'dart:async';

import '../api/generated/app_api.dart' show ErrorCode, TokenPair;
import '../errors/api_exception.dart';
import 'session_store.dart';

typedef TokenExchange = Future<TokenPair> Function(String refreshToken);

/// Refreshes the token pair, at most one exchange at a time.
///
/// Refresh tokens work once, so concurrent 401s must share a single exchange.
class TokenRefresher {
  TokenRefresher({required this.store, required this.exchange});

  final SessionStore store;
  final TokenExchange exchange;
  Future<void>? _inFlight;

  /// Completes once a token newer than [staleToken] is in the store.
  ///
  /// Throws [ApiException]. When the server refuses the refresh token the
  /// session is ended; on network trouble it is kept.
  Future<void> refresh({required String? staleToken}) {
    final session = store.current;
    if (session == null) {
      return Future.error(ApiException.known(ErrorCode.authTokenInvalid, 401));
    }
    // Someone else refreshed between the request and its 401.
    if (session.accessToken != staleToken) return Future.value();
    return _inFlight ??= _exchange(session)
        .whenComplete(() => _inFlight = null);
  }

  Future<void> _exchange(Session session) async {
    try {
      final pair = await exchange(session.refreshToken);
      // The user may have signed out meanwhile.
      if (store.current?.refreshToken != session.refreshToken) {
        throw ApiException.known(ErrorCode.authTokenInvalid, 401);
      }
      await store.save(Session.fromTokens(pair));
    } on ApiException catch (error) {
      if (error.endsSession &&
          store.current?.refreshToken == session.refreshToken) {
        await store.end(SessionEnd.expired);
      }
      rethrow;
    }
  }
}
