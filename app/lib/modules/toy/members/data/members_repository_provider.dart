import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../../core/api/api.dart';
import '../../../../core/api/api_providers.dart';
import '../../../../core/session/session_store.dart';
import '../domain/members_repository.dart';
import 'fake_members_repository.dart';
import 'http_members_repository.dart';

final membersRepositoryProvider = Provider<MembersRepository>((ref) {
  // Another user must not see what was loaded for this one.
  ref.watch(currentUserIdProvider);
  return selectBackend(
    ref,
    fake: FakeMembersRepository.new,
    http: HttpMembersRepository.new,
  );
});

/// The most an account may have.
const maxMembers = 10;

/// Every family member. There are at most [maxMembers].
final membersProvider = FutureProvider.autoDispose<List<Member>>((ref) async {
  final repository = ref.watch(membersRepositoryProvider);
  final members = <Member>[];
  String? cursor;
  do {
    final page = await repository.list(cursor: cursor);
    members.addAll(page.items);
    cursor = page.nextCursor.isEmpty ? null : page.nextCursor;
  } while (cursor != null);
  return members;
});

/// Whether a member's voice can be recognised now.
bool isEnrolled(Member member) =>
    member.voiceprint.state == VoiceprintState.enrolled;
