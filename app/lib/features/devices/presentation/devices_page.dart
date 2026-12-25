import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/i18n/formats.dart';
import '../../../core/paging/paged_notifier.dart';
import '../../../core/routing/app_paths.dart';
import '../../../core/session/session_store.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_icons.dart';
import '../../../core/widgets/app_scaffold.dart';
import '../../../core/widgets/buttons.dart';
import '../../../core/widgets/message_view.dart';
import '../../../core/widgets/refresh_on_return.dart';
import '../devices_strings.dart';
import 'device_card.dart';
import 'devices_controller.dart';

/// First tab: the user's devices.
class DevicesPage extends ConsumerStatefulWidget {
  const DevicesPage({super.key});

  @override
  ConsumerState<DevicesPage> createState() => _DevicesPageState();
}

class _DevicesPageState extends ConsumerState<DevicesPage> {
  /// The shown list is from before a reload that failed.
  bool _stale = false;

  /// [quiet] leaves the telling to the banner.
  Future<void> _refresh({bool quiet = false}) async {
    try {
      await ref.read(devicesControllerProvider.notifier).refresh();
      if (mounted) setState(() => _stale = false);
    } on ApiException catch (error) {
      if (!mounted) return;
      setState(() => _stale = true);
      if (!quiet) showError(context, error);
    }
  }

  void _onReturn() {
    final devices = ref.read(devicesControllerProvider);
    if (devices.hasValue) unawaited(_refresh(quiet: true));
  }

  @override
  Widget build(BuildContext context) {
    final strings = DevicesStrings.of(context);
    final devices = ref.watch(devicesControllerProvider);
    final name = ref.watch(currentUserProvider)?.nickname ?? '';
    final now = DateTime.now();
    return RefreshOnReturn(
      path: AppPaths.devices,
      onReturn: _onReturn,
      child: AppScaffold(
        header: TabHeader(
          overline: AppFormats.of(context).day(now),
          title: strings.greeting(now.hour, name),
          shrinkTitle: name.isEmpty,
          trailing: RoundIconButton(
            key: const Key('devices.add'),
            icon: AppIcons.plus,
            label: strings.addDevice,
            size: AppSizes.addButton,
            iconColor: context.colors.primary,
            onPressed: () => context.go(AppPaths.bindDevice),
          ),
        ),
        body: switch (devices) {
          AsyncValue(:final value?) => _list(context, value),
          AsyncValue(error: _?, isLoading: false) => ErrorView(
            onRetry: () => ref.invalidate(devicesControllerProvider),
          ),
          _ => const LoadingView(),
        },
      ),
    );
  }

  Widget _list(BuildContext context, Paged<Device> devices) {
    final strings = DevicesStrings.of(context);
    // Online ones first, otherwise in the server's order.
    final items = [
      ...devices.items.where((device) => device.online),
      ...devices.items.where((device) => !device.online),
    ];
    final online = items.where((device) => device.online).length;
    final controller = ref.read(devicesControllerProvider.notifier);
    return AppRefresh(
      onRefresh: _refresh,
      onLoadMore: controller.loadMore,
      child: CustomScrollView(
        physics: const AlwaysScrollableScrollPhysics(),
        slivers: [
          if (_stale)
            SliverToBoxAdapter(
              child: RetryBanner(onTap: () => unawaited(_refresh())),
            ),
          if (items.isEmpty)
            SliverFillRemaining(
              hasScrollBody: false,
              child: MessageView(
                icon: AppIcons.plug,
                message: strings.emptyTitle,
                actionLabel: strings.addDevice,
                onAction: () => context.go(AppPaths.bindDevice),
              ),
            )
          else ...[
            if (online > 0)
              SliverToBoxAdapter(
                child: _Chips([(AppIcons.wifi, strings.onlineCount(online))]),
              ),
            SliverToBoxAdapter(
              child: SectionHeader(
                strings.devices,
                note: devices.hasMore
                    ? strings.shown(items.length)
                    : strings.total(items.length),
              ),
            ),
            SliverPadding(
              padding: const EdgeInsets.symmetric(horizontal: AppSpacing.page),
              sliver: SliverList.separated(
                itemCount: (items.length + 1) ~/ 2,
                separatorBuilder: (_, _) =>
                    const SizedBox(height: AppSpacing.cardGap),
                // Two columns; both cards of a row are equally high.
                itemBuilder: (context, row) => IntrinsicHeight(
                  child: Row(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    spacing: AppSpacing.cardGap,
                    children: [
                      for (var i = row * 2; i < row * 2 + 2; i++)
                        Expanded(
                          child: i < items.length
                              ? DeviceCard(
                                  key: ValueKey('device.${items[i].id}'),
                                  device: items[i],
                                  onTap: () =>
                                      context.go(AppPaths.device(items[i].id)),
                                )
                              : const SizedBox.shrink(),
                        ),
                    ],
                  ),
                ),
              ),
            ),
            SliverToBoxAdapter(
              child: LoadMoreFooter(
                loading: devices.loadingMore,
                hasMore: devices.hasMore,
                onLoadMore: () => unawaited(controller.loadMore()),
              ),
            ),
            const SliverToBoxAdapter(child: SizedBox(height: AppSpacing.xxl)),
          ],
        ],
      ),
    );
  }
}

/// A scrolling strip of facts below the title.
class _Chips extends StatelessWidget {
  const _Chips(this.chips);

  final List<(AppIcons, String)> chips;

  @override
  Widget build(BuildContext context) {
    final colors = context.colors;
    return SingleChildScrollView(
      scrollDirection: Axis.horizontal,
      padding: const EdgeInsets.fromLTRB(20, 8, 20, 0),
      child: Row(
        spacing: AppSpacing.xs,
        children: [
          for (final (icon, label) in chips)
            Container(
              constraints: const BoxConstraints(minHeight: 34),
              padding: const EdgeInsets.symmetric(horizontal: AppSpacing.m),
              decoration: BoxDecoration(
                color: colors.glass(0.79),
                borderRadius: BorderRadius.circular(17),
              ),
              child: Row(
                spacing: 6,
                children: [
                  AppIcon(icon, size: 16, color: colors.primary),
                  Text(
                    label,
                    style: context.text.small.copyWith(
                      color: colors.ink,
                      fontWeight: FontWeight.w600,
                    ),
                  ),
                ],
              ),
            ),
        ],
      ),
    );
  }
}
