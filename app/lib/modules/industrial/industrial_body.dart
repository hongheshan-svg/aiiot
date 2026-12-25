import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/api/api.dart';
import '../../core/i18n/core_strings.dart';
import '../../core/modules/product_module.dart';
import '../../core/modules/property_rows.dart';
import '../../core/routing/app_paths.dart';
import '../../core/theme/tokens.dart';
import '../../core/widgets/app_scaffold.dart';
import '../../core/widgets/cards.dart';
import '../../core/widgets/message_view.dart';
import '../../features/alarms/presentation/alarm_card.dart';
import '../../features/alarms/presentation/alarms_controller.dart';
import '../generic/generic_body.dart';

class IndustrialBody extends ConsumerWidget {
  const IndustrialBody({required this.page, super.key});

  final DevicePageData page;

  @override
  Widget build(BuildContext context, WidgetRef ref) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      _ActiveAlarms(page: page),
      GenericBody(
        page: page,
        readings: (properties) =>
            ReadingTiles(page: page, properties: properties),
      ),
    ],
  );
}

class _ActiveAlarms extends ConsumerWidget {
  const _ActiveAlarms({required this.page});

  final DevicePageData page;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final device = page.device;
    final strings = page.strings;
    final filter = (device: device.id, active: true);
    final alarms = ref.watch(alarmsProvider(filter));
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        SectionHeader(strings.activeAlarms),
        switch (alarms) {
          AsyncValue(:final value?) when value.items.isEmpty => Padding(
            padding: const EdgeInsets.symmetric(horizontal: AppSpacing.note),
            child: Text(strings.noActiveAlarms, style: context.text.body),
          ),
          AsyncValue(:final value?) => Column(
            spacing: AppSpacing.cardGap,
            children: [
              // The rest are on the page of alarms.
              for (final alarm in value.items.take(3))
                AlarmCard(
                  alarm: alarm,
                  filter: filter,
                  showDevice: alarm.deviceId != device.id,
                  canAcknowledge: device.bindingRole == BindingRole.owner,
                  onOpen: alarm.deviceId == device.id
                      ? null
                      : () => unawaited(
                          context.push<void>(AppPaths.device(alarm.deviceId)),
                        ),
                ),
            ],
          ),
          AsyncValue(error: _?, isLoading: false) => ErrorView(
            onRetry: () => ref.invalidate(alarmsProvider(filter)),
          ),
          _ => const LoadingView(),
        },
      ],
    );
  }
}

/// Readings as tiles: the number large, with its time and quality below.
class ReadingTiles extends StatelessWidget {
  const ReadingTiles({required this.page, required this.properties, super.key});

  final DevicePageData page;
  final List<ThingProperty> properties;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.symmetric(horizontal: AppSpacing.page),
    child: LayoutBuilder(
      builder: (context, constraints) {
        final large = MediaQuery.textScalerOf(context).scale(14) > 19;
        final columns = large ? 1 : 2;
        final width =
            (constraints.maxWidth - (columns - 1) * AppSpacing.cardGap) /
            columns;
        return Wrap(
          spacing: AppSpacing.cardGap,
          runSpacing: AppSpacing.cardGap,
          children: [
            for (final property in properties)
              SizedBox(width: width, child: _tile(context, property)),
          ],
        );
      },
    ),
  );

  Widget _tile(BuildContext context, ThingProperty property) {
    final strings = page.strings;
    final colors = context.colors;
    final text = context.text;
    final latest = page.device.values
        .where((v) => v.property == property.id)
        .firstOrNull;
    final value = page.shadow?.reported[property.id] ?? latest?.value;
    final doubtful = latest != null && latest.quality != 'good';
    final current = latest != null && latest.value == value;
    return MergeSemantics(
      child: AppCard(
        key: ValueKey('property.${property.id}'),
        margin: EdgeInsets.zero,
        padding: const EdgeInsets.all(AppSpacing.ml),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(property.name, style: text.small),
            Text(
              formatValue(context, strings, property, value),
              style: text.section.copyWith(
                color: doubtful
                    ? colors.warning
                    : page.awake
                    ? null
                    : colors.muted,
              ),
            ),
            if (current)
              Text(
                [
                  relativeTime(context, latest.at),
                  if (doubtful) strings.uncertain,
                ].join(' · '),
                style: text.tiny.copyWith(
                  color: doubtful ? colors.warning : colors.muted,
                ),
              ),
          ],
        ),
      ),
    );
  }
}
