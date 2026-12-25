import 'package:material_ui/material_ui.dart';

import '../../../../core/api/api.dart';
import '../../../../core/theme/tokens.dart';
import '../../../../core/widgets/app_icons.dart';
import '../../../../core/widgets/cards.dart';
import '../members_strings.dart';

/// The picture of a member, or a disc coloured by their role.
class MemberLeading extends StatelessWidget {
  const MemberLeading(this.member, {super.key});

  final Member member;

  @override
  Widget build(BuildContext context) {
    final url = member.avatarUrl;
    if (url != null && url.isNotEmpty) {
      return UserAvatar(url: url, name: member.name, size: AppSizes.rowCircle);
    }
    return IconCircle(
      AppIcons.user,
      tone: member.role == MemberRole.child ? IconTone.orange : IconTone.blue,
    );
  }
}

String roleName(MembersStrings strings, MemberRole role) =>
    role == MemberRole.child ? strings.child : strings.adult;

String voiceprintName(MembersStrings strings, VoiceprintState state) =>
    state == VoiceprintState.enrolled
    ? strings.enrolled
    : state == VoiceprintState.needsEnrolment
    ? strings.needsEnrolment
    : strings.notEnrolled;
