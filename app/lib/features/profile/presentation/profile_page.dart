import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/brand/brand_controller.dart';
import '../../../core/i18n/core_strings.dart';
import '../../../core/modules/module_registry.dart';
import '../../../core/routing/app_paths.dart';
import '../../../core/session/session_store.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_icons.dart';
import '../../../core/widgets/app_scaffold.dart';
import '../../../core/widgets/cards.dart';
import '../../../core/widgets/external_link.dart';
import '../../../core/widgets/message_view.dart';
import '../../../core/widgets/refresh_on_return.dart';
import '../../devices/data/owned_devices.dart';
import '../../push/push_strings.dart';
import '../domain/account.dart';
import '../profile_strings.dart';
import 'profile_providers.dart';

/// Second tab: the account and the settings.
class ProfilePage extends ConsumerWidget {
  const ProfilePage({super.key});

  Future<void> _refresh(BuildContext context, WidgetRef ref) async {
    ref.invalidate(ownedDevicesProvider);
    for (final module in ref.read(moduleRegistryProvider).all) {
      module.refreshAccount(ref);
    }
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
    final owned = ref.watch(ownedDevicesProvider).value;
    final devices = owned?.count;
    final registry = ref.watch(moduleRegistryProvider);
    final version = ref.watch(appVersionProvider).value;
    final brand = ref.watch(brandProvider);
    final support = brand.supportUrl;
    final rows = registry.gather(
      (module) => module.accountRows(
        context,
        ref,
        owned: owned?.modules.contains(module) ?? false,
      ),
    );
    return RefreshOnReturn(
      path: AppPaths.profile,
      onReturn: () {
        ref.invalidate(profileProvider);
        ref.invalidate(ownedDevicesProvider);
        for (final module in registry.all) {
          module.refreshAccount(ref);
        }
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
                        ...rows,
                        if (owned?.modules.any((m) => m.raisesAlarms) ?? false)
                          ListRow(
                            key: const Key('profile.notifications'),
                            icon: AppIcons.bell,
                            title: PushStrings.of(context).title,
                            onTap: () => context.go(AppPaths.notifications),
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
