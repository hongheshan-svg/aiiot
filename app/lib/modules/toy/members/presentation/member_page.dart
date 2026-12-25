import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../../core/api/api.dart';
import '../../../../core/brand/brand_config.dart';
import '../../../../core/brand/brand_controller.dart';
import '../../../../core/errors/error_messages.dart';
import '../../../../core/i18n/core_strings.dart';
import '../../../../core/i18n/formats.dart';
import '../../../../core/theme/tokens.dart';
import '../../../../core/widgets/app_icons.dart';
import '../../../../core/widgets/app_scaffold.dart';
import '../../../../core/widgets/buttons.dart';
import '../../../../core/widgets/cards.dart';
import '../../../../core/widgets/message_view.dart';
import '../../../../core/widgets/overlays.dart';
import '../../toy_paths.dart';
import '../data/members_repository_provider.dart';
import '../members_strings.dart';
import 'member_form.dart';
import 'member_widgets.dart';

/// One family member and their voiceprint.
class MemberDetailPage extends ConsumerStatefulWidget {
  const MemberDetailPage(this.memberId, {super.key});

  final String memberId;

  @override
  ConsumerState<MemberDetailPage> createState() => _MemberDetailPageState();
}

class _MemberDetailPageState extends ConsumerState<MemberDetailPage> {
  bool _busy = false;

  void _leave() =>
      context.canPop() ? context.pop() : context.go(ToyPaths.members);

  void _reload() => ref.invalidate(membersProvider);

  Future<void> _edit(Member member) async {
    if (await showMemberForm(context, member: member) && mounted) _reload();
  }

  Future<void> _enrol() async {
    await context.push<Object?>(ToyPaths.enrolMember(widget.memberId));
    if (mounted) _reload();
  }

  /// Whether deleting [member]'s voiceprint leaves the account without one.
  bool _last(Member member, List<Member> all) =>
      isEnrolled(member) && all.where(isEnrolled).length == 1;

  /// Runs a deletion. True when what was to be deleted is gone.
  Future<bool> _delete(Future<void> Function() action, String done) async {
    final overlay = Overlay.of(context, rootOverlay: true);
    final uncertain = CoreStrings.of(context).resultUncertain;
    setState(() => _busy = true);
    try {
      await action();
      showMessageOn(overlay, done);
      return true;
    } on ApiException catch (error) {
      if (!mounted) return false;
      if (error.matches(ErrorCode.memberNotFound)) return true;
      if (error.outcomeUnknown) {
        showMessage(context, uncertain);
        _reload();
      } else {
        showError(context, error);
      }
      return false;
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _deleteVoiceprint(Member member, List<Member> all) async {
    final strings = MembersStrings.of(context);
    final confirmed = await showConfirmDialog(
      context,
      title: strings.deleteVoiceprint,
      message: [
        strings.deleteVoiceprintMessage(member.name),
        if (_last(member, all)) strings.lastVoiceprint,
      ].join(' '),
      confirmLabel: CoreStrings.of(context).delete,
      destructive: true,
    );
    if (!confirmed || !mounted) return;
    final repository = ref.read(membersRepositoryProvider);
    if (await _delete(
          () => repository.deleteVoiceprint(member.id),
          strings.voiceprintDeleted,
        ) &&
        mounted) {
      _reload();
    }
  }

  Future<void> _deleteMember(Member member, List<Member> all) async {
    final strings = MembersStrings.of(context);
    final confirmed = await showConfirmDialog(
      context,
      title: strings.deleteMemberTitle(member.name),
      message: [
        strings.deleteMemberMessage,
        if (_last(member, all)) strings.lastVoiceprint,
      ].join(' '),
      confirmLabel: CoreStrings.of(context).delete,
      destructive: true,
    );
    if (!confirmed || !mounted) return;
    final repository = ref.read(membersRepositoryProvider);
    if (await _delete(() => repository.delete(member.id), strings.deleted) &&
        mounted) {
      _leave();
    }
  }

  @override
  Widget build(BuildContext context) {
    final strings = MembersStrings.of(context);
    final members = ref.watch(membersProvider);
    // The contract has no operation reading one member.
    final member = members.value
        ?.where((member) => member.id == widget.memberId)
        .firstOrNull;
    return AppScaffold(
      header: SubPageBar(title: member?.name ?? strings.title),
      body: switch (members) {
        _ when member != null => _content(member, members.value!),
        AsyncValue(value: _?, isLoading: false) => MessageView(
          icon: AppIcons.user,
          message: errorMessage(
            context,
            ApiException.known(ErrorCode.memberNotFound, 404),
          ),
        ),
        AsyncValue(error: _?, isLoading: false) => ErrorView(onRetry: _reload),
        _ => const LoadingView(),
      },
    );
  }

  Widget _content(Member member, List<Member> all) {
    final strings = MembersStrings.of(context);
    final enabled = ref.watch(brandProvider).has(BrandFeature.voiceprint);
    final state = member.voiceprint.state;
    final consented = member.voiceprint.consentedAt;
    return ListView(
      padding: const EdgeInsets.only(bottom: AppSpacing.xxl),
      children: [
        const SizedBox(height: AppSpacing.m),
        GroupCard(
          children: [
            ListRow(
              leading: MemberLeading(member),
              title: member.name,
              subtitle: roleName(strings, member.role),
              trailingAction: true,
              trailing: enabled
                  ? TextLink(
                      label: strings.edit,
                      onPressed: _busy ? null : () => unawaited(_edit(member)),
                    )
                  : null,
            ),
          ],
        ),
        SectionHeader(strings.voice),
        GroupCard(
          children: [
            ListRow(
              icon: AppIcons.mic,
              tone: IconTone.purple,
              title: !enabled
                  ? strings.voice
                  : state == VoiceprintState.none
                  ? strings.enrol
                  : strings.enrolAgain,
              value: voiceprintName(strings, state),
              onTap: enabled && !_busy ? () => unawaited(_enrol()) : null,
            ),
          ],
        ),
        if (state != VoiceprintState.none) ...[
          if (consented != null)
            Padding(
              padding: const EdgeInsets.symmetric(
                horizontal: AppSpacing.note,
                vertical: AppSpacing.s,
              ),
              child: Text(
                strings.consentedAt(AppFormats.of(context).date(consented)),
                style: context.text.small,
              ),
            ),
          const SizedBox(height: AppSpacing.s),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: AppSpacing.page),
            child: AppButton(
              label: strings.deleteVoiceprint,
              kind: AppButtonKind.dangerTint,
              onPressed: _busy
                  ? null
                  : () => unawaited(_deleteVoiceprint(member, all)),
            ),
          ),
        ],
        const SizedBox(height: AppSpacing.l),
        AppButton(
          label: strings.deleteMember,
          kind: AppButtonKind.dangerText,
          onPressed: _busy ? null : () => unawaited(_deleteMember(member, all)),
        ),
      ],
    );
  }
}
