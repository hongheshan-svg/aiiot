import '../../../../core/api/api.dart';
import '../../../../core/fake/fake_client.dart';
import '../../../../core/recorder/recording.dart';
import '../domain/members_repository.dart';

class FakeMembersRepository implements MembersRepository {
  const FakeMembersRepository(this._client);

  final FakeClient _client;

  @override
  Future<PageResult<Member>> list({String? cursor}) => _client.call(
    (backend, account) => backend.page(account.members, cursor: cursor),
  );

  @override
  Future<Member> create({required String name, required MemberRole role}) =>
      _client.call(
        (backend, account) =>
            backend.createMember(account, name: name, role: role),
      );

  @override
  Future<Member> update(String id, {String? name, MemberRole? role}) =>
      _client.call(
        (backend, account) =>
            backend.updateMember(account, id, name: name, role: role),
      );

  @override
  Future<void> delete(String id) =>
      _client.call((backend, account) => backend.deleteMember(account, id));

  @override
  Future<Member> enrol(
    String id, {
    required List<Recording> recordings,
    required bool consent,
  }) => _client.call(
    (backend, account) => backend.enrolVoiceprint(
      account,
      id,
      recordings: [for (final recording in recordings) recording.wav],
      consent: consent,
    ),
  );

  @override
  Future<void> deleteVoiceprint(String id) =>
      _client.call((backend, account) => backend.deleteVoiceprint(account, id));
}
