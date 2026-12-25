import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/api/api.dart';
import '../../core/i18n/core_strings.dart';
import '../../core/modules/module_guard.dart';
import '../../core/modules/module_registry.dart';
import '../../core/modules/product_module.dart';
import '../../core/modules/property_rows.dart';
import '../../core/routing/app_paths.dart';
import '../../core/routing/open_from_device.dart';
import '../../core/theme/tokens.dart';
import '../../core/widgets/app_icons.dart';
import '../../core/widgets/app_scaffold.dart';
import '../../core/widgets/buttons.dart';
import '../../core/widgets/cards.dart';
import '../../core/widgets/message_view.dart';
import '../../features/devices/presentation/device_controllers.dart';
import '../../features/devices/presentation/service_tile.dart';
import '../../features/devices/presentation/trends_page.dart';

/// The sections of a device page, the devices behind it and the pages about it,
/// all from what the server sends.
class GenericBody extends ConsumerWidget {
  const GenericBody({required this.page, this.readings, super.key});

  final DevicePageData page;

  /// How to show the read-only properties of a section; rows by default.
  final Widget Function(List<ThingProperty> properties)? readings;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final device = page.device;
    final strings = page.strings;
    final services = ref.watch(servicesProvider(device.id)).value ?? const [];
    final sections =
        device.display.sections ??
        [
          DisplaySection(
            title: strings.readings,
            properties: [for (final p in device.properties) p.id],
            services: const [],
            trend: false,
          ),
        ];
    final onPage = {for (final s in sections) ...s.services};
    final others = services.any((s) => !s.named || !onPage.contains(s.id));
    final registry = ref.watch(moduleRegistryProvider);
    final alarms = registry.of(device.display.module).raisesAlarms;
    final behind = device.parentId != null;
    void open(String path) =>
        openFromDevice(context, path, behindGateway: behind);
    final trendable = {for (final p in trendProperties(device)) p.id};
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        for (final section in sections)
          _Section(
            page: page,
            section: section,
            services: [
              for (final id in section.services)
                ...services.where((s) => s.id == id),
            ],
            readings: readings,
            onTrend: section.properties.any(trendable.contains)
                ? () => open(
                    AppPaths.deviceTrends(
                      device.id,
                      section.properties.firstWhere(trendable.contains),
                    ),
                  )
                : null,
          ),
        if (device.childCount > 0) ChildDevices(page: page),
        if (alarms ||
            others ||
            device.product.capabilities.contains('ota')) ...[
          const SizedBox(height: AppSpacing.l),
          GroupCard(
            children: [
              if (alarms)
                ListRow(
                  key: const Key('detail.alarms'),
                  title: strings.allAlarms,
                  icon: AppIcons.bell,
                  tone: device.activeAlarms > 0 ? IconTone.red : IconTone.gray,
                  value: device.activeAlarms > 0
                      ? '${device.activeAlarms}'
                      : null,
                  onTap: () => open(AppPaths.deviceAlarms(device.id)),
                ),
              if (others)
                ListRow(
                  key: const Key('detail.services'),
                  title: strings.advanced,
                  icon: AppIcons.grid,
                  tone: IconTone.green,
                  onTap: () => open(AppPaths.deviceServices(device.id)),
                ),
              if (device.product.capabilities.contains('ota'))
                ListRow(
                  key: const Key('detail.firmware'),
                  title: strings.firmwareTitle,
                  icon: AppIcons.chip,
                  value: device.firmwareVersion,
                  onTap: () => open(AppPaths.deviceFirmware(device.id)),
                ),
            ],
          ),
        ],
      ],
    );
  }
}

class _Section extends StatelessWidget {
  const _Section({
    required this.page,
    required this.section,
    required this.services,
    required this.readings,
    required this.onTrend,
  });

  final DevicePageData page;
  final DisplaySection section;
  final List<ThingService> services;
  final Widget Function(List<ThingProperty> properties)? readings;
  final VoidCallback? onTrend;

  @override
  Widget build(BuildContext context) {
    final properties = [
      for (final id in section.properties) ?page.property(id),
    ];
    final readOnly = readings == null
        ? const <ThingProperty>[]
        : [
            for (final p in properties)
              if (p.access == ThingPropertyAccess.r) p,
          ];
    final rows = [
      for (final p in properties)
        if (!readOnly.contains(p))
          if (p.access == ThingPropertyAccess.r &&
              page.device.values.any((v) => v.property == p.id))
            ReadingRow(page: page, property: p)
          else
            page.row(p),
      for (final service in services)
        ServiceTile(
          device: page.device,
          service: service,
          strings: page.strings,
        ),
    ];
    if (rows.isEmpty && readOnly.isEmpty) return const SizedBox.shrink();
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        SectionHeader(
          section.title,
          actionLabel: onTrend == null ? null : page.strings.trends,
          onAction: onTrend,
        ),
        if (readOnly.isNotEmpty) readings!(readOnly),
        if (readOnly.isNotEmpty && rows.isNotEmpty)
          const SizedBox(height: AppSpacing.cardGap),
        if (rows.isNotEmpty) GroupCard(children: rows),
      ],
    );
  }
}

/// A read-only value with the time and quality it was recorded with, where the
/// server says them.
class ReadingRow extends StatelessWidget {
  const ReadingRow({required this.page, required this.property, super.key});

  final DevicePageData page;
  final ThingProperty property;

  @override
  Widget build(BuildContext context) {
    final latest = page.device.values.firstWhere(
      (v) => v.property == property.id,
    );
    final value = page.shadow?.reported[property.id] ?? latest.value;
    final (icon, tone) = propertyLook(property.id);
    final doubtful = latest.quality != 'good';
    // The time belongs to the value only while both are the same.
    final current = latest.value == value;
    return ListRow(
      key: ValueKey('property.${property.id}'),
      title: property.name,
      subtitle: current
          ? [
              page.strings.readAt(relativeTime(context, latest.at)),
              if (doubtful) page.strings.uncertain,
            ].join(' · ')
          : null,
      icon: icon,
      tone: page.awake && !doubtful ? tone : IconTone.gray,
      value: formatValue(context, page.strings, property, value),
    );
  }
}

/// The devices behind a gateway.
class ChildDevices extends ConsumerWidget {
  const ChildDevices({required this.page, super.key});

  final DevicePageData page;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final strings = page.strings;
    final id = page.device.id;
    final children = ref.watch(childrenProvider(id));
    final registry = ref.watch(moduleRegistryProvider);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        SectionHeader(strings.childDevices, note: '${page.device.childCount}'),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: AppSpacing.page),
          child: switch (children) {
            AsyncValue(:final value?) => Column(
              spacing: AppSpacing.cardGap,
              children: [
                if (value.items.isEmpty)
                  Text(strings.noChildDevices, style: context.text.body),
                for (final child in value.items)
                  Builder(
                    key: ValueKey('device.${child.id}'),
                    builder: (context) {
                      void open() => unawaited(
                        context.push<void>(AppPaths.device(child.id)),
                      );
                      final module = registry.of(child.display.module);
                      return ModuleGuard(
                        builder: (context) =>
                            module.homeCard(context, child, open),
                        fallback: (context) =>
                            registry.fallback.homeCard(context, child, open),
                      );
                    },
                  ),
                if (value.hasMore)
                  TextLink(
                    label: CoreStrings.of(context).loadMore,
                    onPressed: () => unawaited(
                      ref.read(childrenProvider(id).notifier).loadMore(),
                    ),
                  ),
              ],
            ),
            AsyncValue(error: _?, isLoading: false) => ErrorView(
              onRetry: () => ref.invalidate(childrenProvider(id)),
            ),
            _ => const LoadingView(),
          },
        ),
      ],
    );
  }
}
