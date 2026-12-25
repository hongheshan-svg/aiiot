import '../../../core/api/api.dart';
import '../../../core/fake/fake_client.dart';
import '../domain/profile_repository.dart';

class FakeProfileRepository implements ProfileRepository {
  const FakeProfileRepository(this._client);

  final FakeClient _client;

  @override
  Future<User> get() => _client.call((backend, account) => account.user);

  @override
  Future<User> update({String? nickname, String? avatarUrl}) =>
      _client.call((backend, account) {
        final user = account.user;
        return account.user = user.copyWith(
          nickname: nickname ?? user.nickname,
          avatarUrl: switch (avatarUrl) {
            null => user.avatarUrl,
            '' => null,
            _ => avatarUrl,
          },
        );
      });

  @override
  Future<void> deleteAccount() => _client.call((backend, account) {
    backend.accounts.remove(account.user.id);
  });
}
