import 'package:material_ui/material_ui.dart';

import '../../core/api/api.dart';
import '../../core/i18n/core_strings.dart';
import '../../core/modules/device_look.dart';
import '../../core/modules/device_strings.dart';
import '../../core/modules/property_rows.dart';
import '../../core/theme/tokens.dart';
import '../../core/widgets/app_icons.dart';
import '../../core/widgets/cards.dart';
import 'alarm_badge.dart';

/// The home card of any product: who it is, how it is, and the values its
/// product puts on the card.
class GenericCard extends StatelessWidget {
  const GenericCard({
    required this.device,
    required this.strings,
    required this.icon,
    required this.tone,
    required this.onTap,
    super.key,
  });

  final Device device;
  final DeviceStrings strings;
  final AppIcons icon;
  final IconTone tone;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final colors = context.colors;
    final text = context.text;
    final awake = isAwake(online: device.online, status: device.status);
    final card = device.display.card;
    final status = [
      statusText(strings, online: device.online, status: device.status),
      if (device.childCount > 0) strings.childCount(device.childCount),
      if (device.address case final address?) strings.address(address),
    ].join(' · ');
    return MergeSemantics(
      child: AppCard(
        margin: EdgeInsets.zero,
        padding: const EdgeInsets.all(AppSpacing.ml),
        radius: AppRadii.device,
        color: awake ? null : colors.glass(0.5),
        shadow: awake,
        onTap: onTap,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Row(
              spacing: AppSpacing.m,
              children: [
                ProductIcon(
                  display: device.display,
                  fallback: icon,
                  tone: tone,
                  awake: awake,
                ),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        device.name,
                        style: awake
                            ? text.cardName
                            : text.cardName.copyWith(color: colors.muted),
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis,
                      ),
                      Text(status, style: text.small),
                    ],
                  ),
                ),
                if (device.activeAlarms > 0)
                  AlarmBadge(
                    count: device.activeAlarms,
                    severity: device.alarmSeverity?.toJson(),
                  ),
              ],
            ),
            if (card.isNotEmpty) ...[
              const SizedBox(height: AppSpacing.m),
              LayoutBuilder(
                builder: (context, constraints) {
                  // Three in a row, two where the text would be cut.
                  final large = MediaQuery.textScalerOf(context).scale(14) > 19;
                  final columns = large
                      ? 1
                      : constraints.maxWidth < 280 && card.length > 2
                      ? 2
                      : card.length;
                  final width =
                      (constraints.maxWidth - (columns - 1) * AppSpacing.s) /
                      columns;
                  return Wrap(
                    spacing: AppSpacing.s,
                    runSpacing: AppSpacing.s,
                    children: [
                      for (final property in card)
                        SizedBox(
                          width: width,
                          child: _CardValue(
                            property: property,
                            latest: device.values
                                .where((v) => v.property == property.id)
                                .firstOrNull,
                            strings: strings,
                            awake: awake,
                          ),
                        ),
                    ],
                  );
                },
              ),
            ],
          ],
        ),
      ),
    );
  }
}

/// One value of the card, with its age.
class _CardValue extends StatelessWidget {
  const _CardValue({
    required this.property,
    required this.latest,
    required this.strings,
    required this.awake,
  });

  final ThingProperty property;

  /// Null while there is no recorded value.
  final LatestValue? latest;
  final DeviceStrings strings;
  final bool awake;

  @override
  Widget build(BuildContext context) {
    final colors = context.colors;
    final text = context.text;
    final latest = this.latest;
    final doubtful = latest != null && latest.quality != 'good';
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(property.name, style: text.tiny),
        Text(
          formatValue(context, strings, property, latest?.value),
          style: text.cardName.copyWith(
            color: doubtful
                ? colors.warning
                : awake
                ? null
                : colors.muted,
          ),
        ),
        if (latest != null)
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
    );
  }
}
