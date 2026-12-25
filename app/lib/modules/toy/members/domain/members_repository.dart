import '../../../../core/api/api.dart';
import '../../../../core/recorder/recording.dart';

/// Family members and their voiceprints. Every method throws [ApiException].
abstract interface class MembersRepository {
  /// Oldest first.
  Future<PageResult<Member>> list({String? cursor});

  Future<Member> create({required String name, required MemberRole role});

  /// Changes only the given fields. A new role removes the voiceprint.
  Future<Member> update(String id, {String? name, MemberRole? role});

  Future<void> delete(String id);

  /// [recordings] are three; [consent] was given on screen.
  Future<Member> enrol(
    String id, {
    required List<Recording> recordings,
    required bool consent,
  });

  Future<void> deleteVoiceprint(String id);
}
