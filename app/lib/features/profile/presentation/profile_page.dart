import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/brand/brand_config.dart';
import '../../../core/brand/brand_controller.dart';
import '../../../core/i18n/core_strings.dart';
import '../../../core/i18n/formats.dart';
import '../../../core/routing/app_paths.dart';
import '../../../core/session/session_store.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_icons.dart';
import '../../../core/widgets/app_scaffold.dart';
import '../../../core/widgets/cards.dart';
import '../../../core/widgets/external_link.dart';
import '../../../core/widgets/message_view.dart';
import '../../../core/widgets/refresh_on_return.dart';
import '../../members/data/members_repository_provider.dart';
import '../../voices/data/voices_repository_provider.dart';
import '../domain/account.dart';
import '../profile_strings.dart';
import 'profile_providers.dart';

/// Second tab: the account and the settings.
class ProfilePage extends ConsumerWidget {
  const ProfilePage({super.key});

  Future<void> _refresh(BuildContext context, WidgetRef ref) async {
    ref.invalidate(deviceCountProvider);
    ref.invalidate(clonedVoicesProvider);
    ref.invalidate(membersProvider);
    try {
      final _ = await ref.refresh(profileProvider.future);
    } on ApiException catch (error) {
      if (context.mounted) showError(context, error);
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final strings = ProfileStrings.of(context);
    final user = ref.watch(currentUserProvider);
    final profile = ref.watch(profileProvider);
    final devices = ref.watch(deviceCountProvider).value;
    final version = ref.watch(appVersionProvider).value;
    final brand = ref.watch(brandProvider);
    final support = brand.supportUrl;
    // An entry stays while there is something to delete.
    final voices = ref.watch(clonedVoicesProvider).value?.length;
    final members = ref.watch(membersProvider).value?.length;
    final formats = AppFormats.of(context);
    final showVoices = brand.has(BrandFeature.voiceClone) || (voices ?? 0) > 0;
    final showMembers =
        brand.has(BrandFeature.voiceprint) || (members ?? 0) > 0;
    return RefreshOnReturn(
      path: AppPaths.profile,
      onReturn: () {
        ref.invalidate(profileProvider);
        ref.invalidate(deviceCountProvider);
        ref.invalidate(clonedVoicesProvider);
        ref.invalidate(membersProvider);
      },
      child: AppScaffold(
        header: TabHeader(title: strings.title),
        // Signing out leaves this page empty for a moment.
        body: user == null
            ? const LoadingView()
            : AppRefresh(
                onRefresh: () => _refresh(context, ref),
                child: ListView(
                  physics: const AlwaysScrollableScrollPhysics(),
                  padding: const EdgeInsets.only(
                    top: AppSpacing.xs,
                    bottom: AppSpacing.xxl,
                  ),
                  children: [
                    if (profile.hasError && !profile.isLoading) ...[
                      RetryBanner(
                        message: strings.profileStale,
                        onTap: () => unawaited(_refresh(context, ref)),
                      ),
                      const SizedBox(height: AppSpacing.m),
                    ],
                    _AccountCard(
                      user: user,
                      details: [
                        maskedAccount(user),
                        if (devices != null) strings.devices(devices),
                      ].join(' · '),
                    ),
                    const SizedBox(height: AppSpacing.l),
                    GroupCard(
                      children: [
                        if (showVoices)
                          ListRow(
                            key: const Key('profile.voices'),
                            icon: AppIcons.mic,
                            tone: IconTone.green,
                            title: strings.myVoices,
                            value: (voices ?? 0) == 0
                                ? null
                                : strings.voiceCount(formats.number(voices!)),
                            onTap: () => context.push(AppPaths.voices),
                          ),
                        if (showMembers)
                          ListRow(
                            key: const Key('profile.members'),
                            icon: AppIcons.user,
                            title: strings.familyMembers,
                            value: (members ?? 0) == 0
                                ? null
                                : strings.memberCount(formats.number(members!)),
                            onTap: () => context.push(AppPaths.members),
                          ),
                        ListRow(
                          key: const Key('profile.settings'),
                          icon: AppIcons.gear,
                          tone: IconTone.gray,
                          title: strings.settings,
                          value: strings.settingsValue,
                          onTap: () => context.go(AppPaths.settings),
                        ),
                        ListRow(
                          icon: AppIcons.info,
                          tone: IconTone.gray,
                          title: strings.about,
                          value: version == null
                              ? null
                              : strings.version(version),
                          onTap: () => context.go(AppPaths.legal),
                        ),
                        if (support != null && support.isNotEmpty)
                          ListRow(
                            icon: AppIcons.info,
                            tone: IconTone.gray,
                            title: strings.help,
                            onTap: () => unawaited(openWebPage(support)),
                          ),
                      ],
                    ),
                  ],
                ),
              ),
      ),
    );
  }
}

class _AccountCard extends StatelessWidget {
  const _AccountCard({required this.user, required this.details});

  final User user;
  final String details;

  @override
  Widget build(BuildContext context) => AppCard(
    key: const Key('profile.account'),
    padding: const EdgeInsets.symmetric(
      horizontal: AppSpacing.l,
      vertical: AppSpacing.ml,
    ),
    onTap: () => context.go(AppPaths.editProfile),
    child: Semantics(
      button: true,
      hint: CoreStrings.of(context).more,
      child: Row(
        children: [
          UserAvatar(url: user.avatarUrl, name: user.nickname),
          const SizedBox(width: AppSpacing.m),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  user.nickname,
                  style: context.text.section,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
                Text(details, style: context.text.small),
              ],
            ),
          ),
          AppIcon(
            AppIcons.next,
            size: AppSizes.chevron,
            color: context.colors.faint,
          ),
        ],
      ),
    ),
  );
}
