import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/paging/paged_notifier.dart';
import '../../../core/routing/app_paths.dart';
import '../../../core/session/session_store.dart';
import '../../../core/widgets/content_width.dart';
import '../../../core/widgets/message_view.dart';
import '../../../core/widgets/toy_avatar.dart';
import '../devices_strings.dart';
import 'device_card.dart';
import 'devices_controller.dart';

/// First tab: the user's toys.
class DevicesPage extends ConsumerWidget {
  const DevicesPage({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final strings = DevicesStrings.of(context);
    final devices = ref.watch(devicesControllerProvider);
    final hasDevices = devices.value?.items.isNotEmpty ?? false;
    return Scaffold(
      floatingActionButton: hasDevices
          ? FloatingActionButton.extended(
              onPressed: () => context.go(AppPaths.bindDevice),
              icon: const Icon(Icons.add_rounded),
              label: Text(strings.addDevice),
            )
          : null,
      body: SafeArea(
        bottom: false,
        child: ContentWidth(
          child: switch (devices) {
            AsyncValue(:final value?) => _DeviceList(devices: value),
            AsyncValue(:final error?, isLoading: false) => ErrorView(
              error: error,
              onRetry: () => ref.invalidate(devicesControllerProvider),
            ),
            _ => const Center(child: CircularProgressIndicator()),
          },
        ),
      ),
    );
  }
}

class _DeviceList extends ConsumerWidget {
  const _DeviceList({required this.devices});

  final Paged<Device> devices;

  Future<void> _refresh(BuildContext context, WidgetRef ref) async {
    try {
      await ref.read(devicesControllerProvider.notifier).refresh();
    } on ApiException catch (error) {
      if (context.mounted) showError(context, error);
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final items = devices.items;
    return RefreshIndicator(
      onRefresh: () => _refresh(context, ref),
      child: NotificationListener<ScrollEndNotification>(
        onNotification: (notification) {
          if (notification.metrics.extentAfter < 200) {
            unawaited(ref.read(devicesControllerProvider.notifier).loadMore());
          }
          return false;
        },
        child: CustomScrollView(
          physics: const AlwaysScrollableScrollPhysics(),
          slivers: items.isEmpty
              ? [
                  const SliverFillRemaining(
                    hasScrollBody: false,
                    child: _Empty(),
                  ),
                ]
              : [
                  SliverToBoxAdapter(child: _Header(devices: items)),
                  SliverPadding(
                    // Leaves room for the floating button.
                    padding: const EdgeInsets.fromLTRB(20, 0, 20, 104),
                    sliver: SliverList.separated(
                      itemCount: items.length,
                      separatorBuilder: (_, _) => const SizedBox(height: 12),
                      itemBuilder: (context, index) => DeviceCard(
                        device: items[index],
                        onTap: () =>
                            context.go(AppPaths.device(items[index].id)),
                      ),
                    ),
                  ),
                  if (devices.loadingMore)
                    const SliverToBoxAdapter(
                      child: Center(child: CircularProgressIndicator()),
                    ),
                ],
        ),
      ),
    );
  }
}

class _Header extends ConsumerWidget {
  const _Header({required this.devices});

  final List<Device> devices;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context);
    final strings = DevicesStrings.of(context);
    final name = ref.watch(currentUserProvider)?.nickname ?? '';
    final online = devices.where((device) => device.online).length;
    return Padding(
      padding: const EdgeInsets.fromLTRB(20, 24, 20, 20),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            strings.greeting(DateTime.now().hour, name),
            style: theme.textTheme.headlineSmall,
          ),
          const SizedBox(height: 4),
          Text(
            strings.overview(devices.length, online),
            style: theme.textTheme.bodyLarge?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
        ],
      ),
    );
  }
}

class _Empty extends StatelessWidget {
  const _Empty();

  @override
  Widget build(BuildContext context) {
    final strings = DevicesStrings.of(context);
    return MessageView(
      image: const ToyAvatar(seed: 'a', awake: false, size: 128),
      title: strings.emptyTitle,
      message: strings.emptyMessage,
      action: FilledButton.icon(
        onPressed: () => context.go(AppPaths.bindDevice),
        icon: const Icon(Icons.add_rounded),
        label: Text(strings.addDevice),
      ),
    );
  }
}
