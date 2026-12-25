import '../../../core/api/api.dart';
import '../../../core/api/http_call.dart';
import '../domain/auth_repository.dart';

class HttpAuthRepository implements AuthRepository {
  HttpAuthRepository(AppApi api) : _auth = api.auth;

  final AuthClient _auth;

  @override
  Future<SmsSendResult> sendSmsCode(String phone) =>
      httpCall(() => _auth.sendSmsCode(body: SmsSendRequest(phone: phone)));

  @override
  Future<TokenPair> loginWithSms({
    required String phone,
    required String code,
  }) => httpCall(
    () => _auth.loginWithSms(
      body: SmsLoginRequest(phone: phone, code: code),
    ),
  );

  @override
  Future<TokenPair> registerWithEmail({
    required String email,
    required String password,
    required String nickname,
  }) {
    final key = newIdempotencyKey();
    return httpCall(
      () => _auth.registerWithEmail(
        idempotencyKey: key,
        body: EmailRegisterRequest(
          email: email,
          password: password,
          nickname: nickname,
        ),
      ),
    );
  }

  @override
  Future<TokenPair> loginWithEmail({
    required String email,
    required String password,
  }) => httpCall(
    () => _auth.loginWithEmail(
      body: EmailLoginRequest(email: email, password: password),
    ),
  );

  @override
  Future<void> logout(String refreshToken) => httpCall(
    () => _auth.logout(body: RefreshRequest(refreshToken: refreshToken)),
  );
}
