import '../../../core/api/api.dart';
import '../../../core/api/http_call.dart';
import '../domain/profile_repository.dart';

class HttpProfileRepository implements ProfileRepository {
  HttpProfileRepository(AppApi api) : _me = api.me;

  final MeClient _me;

  @override
  Future<User> get() => httpCall(_me.getMe);

  @override
  Future<User> update({String? nickname, String? avatarUrl, String? locale}) =>
      httpCall(
        () => _me.updateMe(
          body: UserUpdate(
            nickname: nickname,
            avatarUrl: avatarUrl,
            locale: locale,
          ),
        ),
      );

  @override
  Future<void> deleteAccount() => httpCall(_me.deleteMe);
}
