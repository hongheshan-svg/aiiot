import 'package:dio/dio.dart' show MultipartFile;

import '../../../../core/api/api.dart';
import '../../../../core/api/http_call.dart';
import '../../../../core/recorder/recording.dart';
import '../domain/members_repository.dart';

class HttpMembersRepository implements MembersRepository {
  HttpMembersRepository(AppApi api) : _members = api.members;

  final MembersClient _members;

  @override
  Future<PageResult<Member>> list({String? cursor}) => httpCall(() async {
    final page = await _members.listMembers(cursor: cursor);
    return PageResult(page.items, nextCursor: page.nextCursor);
  });

  @override
  Future<Member> create({required String name, required MemberRole role}) {
    final key = newIdempotencyKey();
    return httpCall(
      () => _members.createMember(
        idempotencyKey: key,
        body: MemberCreate(name: name, role: role),
      ),
    );
  }

  @override
  Future<Member> update(String id, {String? name, MemberRole? role}) =>
      httpCall(
        () => _members.updateMember(
          memberId: id,
          body: MemberUpdate(name: name, role: role),
        ),
      );

  @override
  Future<void> delete(String id) =>
      httpCall(() => _members.deleteMember(memberId: id));

  @override
  Future<Member> enrol(
    String id, {
    required List<Recording> recordings,
    required bool consent,
  }) => httpCall(
    () => _members.enrolVoiceprint(
      memberId: id,
      recordings: [
        for (final (index, recording) in recordings.indexed)
          MultipartFile.fromBytes(
            recording.wav,
            filename: 'recording-${index + 1}.wav',
          ),
      ],
      consent: consent,
    ),
  );

  @override
  Future<void> deleteVoiceprint(String id) =>
      httpCall(() => _members.deleteVoiceprint(memberId: id));
}
