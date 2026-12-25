import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../../core/api/api.dart';
import '../../../../core/brand/brand_config.dart';
import '../../../../core/brand/brand_controller.dart';
import '../../../../core/theme/tokens.dart';
import '../../../../core/widgets/app_icons.dart';
import '../../../../core/widgets/app_scaffold.dart';
import '../../../../core/widgets/buttons.dart';
import '../../../../core/widgets/cards.dart';
import '../../../../core/widgets/message_view.dart';
import '../../toy_paths.dart';
import '../data/members_repository_provider.dart';
import '../members_strings.dart';
import 'member_form.dart';
import 'member_widgets.dart';

/// The family members of the account.
class MembersPage extends ConsumerWidget {
  const MembersPage({super.key});

  Future<void> _refresh(BuildContext context, WidgetRef ref) async {
    try {
      final _ = await ref.refresh(membersProvider.future);
    } on ApiException catch (error) {
      if (context.mounted) showError(context, error);
    }
  }

  Future<void> _add(BuildContext context, WidgetRef ref) async {
    if (await showMemberForm(context) && context.mounted) {
      ref.invalidate(membersProvider);
    }
  }

  Future<void> _open(BuildContext context, WidgetRef ref, Member member) async {
    await context.push<Object?>(ToyPaths.member(member.id));
    if (context.mounted) ref.invalidate(membersProvider);
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final strings = MembersStrings.of(context);
    final members = ref.watch(membersProvider);
    final enabled = ref.watch(brandProvider).has(BrandFeature.voiceprint);

    Widget note(String message) => Padding(
      padding: const EdgeInsets.symmetric(
        horizontal: AppSpacing.note,
        vertical: AppSpacing.xxs,
      ),
      child: Text(message, style: context.text.small),
    );

    return AppScaffold(
      header: SubPageBar(title: strings.title),
      body: switch (members) {
        AsyncValue(:final value?) => AppRefresh(
          onRefresh: () => _refresh(context, ref),
          child: ListView(
            physics: const AlwaysScrollableScrollPhysics(),
            padding: const EdgeInsets.only(
              top: AppSpacing.xs,
              bottom: AppSpacing.xxl,
            ),
            children: [
              if (members.hasError && !members.isLoading)
                RetryBanner(onTap: () => unawaited(_refresh(context, ref))),
              if (enabled) ...[
                note(strings.intro),
                note(strings.notPassword),
              ] else
                note(strings.off),
              const SizedBox(height: AppSpacing.m),
              if (value.isEmpty)
                MessageView(
                  icon: AppIcons.user,
                  message: strings.empty,
                  actionLabel: enabled ? strings.add : null,
                  onAction: () => unawaited(_add(context, ref)),
                )
              else ...[
                GroupCard(
                  children: [
                    for (final member in value)
                      ListRow(
                        key: ValueKey(member.id),
                        leading: MemberLeading(member),
                        title: member.name,
                        subtitle: roleName(strings, member.role),
                        value: voiceprintName(strings, member.voiceprint.state),
                        onTap: () => unawaited(_open(context, ref, member)),
                      ),
                  ],
                ),
                const SizedBox(height: AppSpacing.l),
                if (enabled && value.length >= maxMembers)
                  note(strings.limitReached)
                else if (enabled)
                  Padding(
                    padding: const EdgeInsets.symmetric(
                      horizontal: AppSpacing.page,
                    ),
                    child: AppButton(
                      label: strings.add,
                      onPressed: () => unawaited(_add(context, ref)),
                    ),
                  ),
              ],
            ],
          ),
        ),
        AsyncValue(error: _?, isLoading: false) => ErrorView(
          onRetry: () => ref.invalidate(membersProvider),
        ),
        _ => const LoadingView(),
      },
    );
  }
}
