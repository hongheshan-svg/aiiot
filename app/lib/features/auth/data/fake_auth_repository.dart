import '../../../core/api/api.dart';
import '../../../core/fake/fake_client.dart';
import '../domain/auth_repository.dart';

class FakeAuthRepository implements AuthRepository {
  const FakeAuthRepository(this._client);

  final FakeClient _client;

  @override
  Future<SmsSendResult> sendSmsCode(String phone) => _client.anonymous(
    (_) => const SmsSendResult(resendAfter: 60, expiresIn: 300),
  );

  @override
  Future<TokenPair> loginWithSms({
    required String phone,
    required String code,
  }) => _client.anonymous((backend) => backend.loginWithSms(phone, code));

  @override
  Future<TokenPair> registerWithEmail({
    required String email,
    required String password,
    required String nickname,
  }) => _client.anonymous(
    (backend) => backend.registerWithEmail(email, password, nickname),
  );

  @override
  Future<TokenPair> loginWithEmail({
    required String email,
    required String password,
  }) => _client.anonymous((backend) => backend.loginWithEmail(email, password));

  @override
  Future<void> logout(String refreshToken) =>
      _client.anonymous((backend) => backend.logout(refreshToken));
}
