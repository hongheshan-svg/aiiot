import '../../../core/api/api.dart';

/// Sign-in and sign-out. Every method throws [ApiException].
///
/// Token refresh is not here: it belongs to `core/session/token_refresher.dart`.
abstract interface class AuthRepository {
  /// [phone] is E.164.
  Future<SmsSendResult> sendSmsCode(String phone);

  /// Creates the account on first use.
  Future<TokenPair> loginWithSms({required String phone, required String code});

  Future<TokenPair> registerWithEmail({
    required String email,
    required String password,
    required String nickname,
  });

  Future<TokenPair> loginWithEmail({
    required String email,
    required String password,
  });

  /// Revokes the token on the server.
  Future<void> logout(String refreshToken);
}
