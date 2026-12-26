import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/i18n/formats.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_icons.dart';
import '../../../core/widgets/buttons.dart';
import '../../../core/widgets/cards.dart';
import '../../../core/widgets/message_view.dart';
import '../alarms_strings.dart';
import 'alarms_controller.dart';

/// The sentence of an alarm, from its values.
String alarmMessage(BuildContext context, Alarm alarm) {
  final formats = AppFormats.of(context);
  String amount(num value) {
    final number = formats.number(value);
    final unit = alarm.unit ?? '';
    if (unit.isEmpty) return number;
    return unit == '%' ? '$number%' : '$number $unit';
  }

  return AlarmsStrings.of(context).message(
    alarm.propertyName,
    amount(alarm.value),
    alarm.comparison,
    alarm.threshold == null ? null : amount(alarm.threshold!),
  );
}

/// One alarm, and the button acknowledging it.
class AlarmCard extends ConsumerStatefulWidget {
  const AlarmCard({
    required this.alarm,
    required this.filter,
    this.canAcknowledge = true,
    this.showDevice = true,
    this.highlighted = false,
    this.onOpen,
    super.key,
  });

  final Alarm alarm;

  /// The list it is in.
  final AlarmFilter filter;

  /// False for a member of the device, who may not.
  final bool canAcknowledge;
  final bool showDevice;

  /// The one a notification led to.
  final bool highlighted;
  final VoidCallback? onOpen;

  @override
  ConsumerState<AlarmCard> createState() => _AlarmCardState();
}

class _AlarmCardState extends ConsumerState<AlarmCard> {
  bool _busy = false;

  Future<void> _acknowledge() async {
    setState(() => _busy = true);
    try {
      await ref
          .read(alarmsProvider(widget.filter).notifier)
          .acknowledge(widget.alarm.id);
    } on ApiException catch (error) {
      if (mounted) showError(context, error);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final alarm = widget.alarm;
    final strings = AlarmsStrings.of(context);
    final formats = AppFormats.of(context);
    final colors = context.colors;
    final text = context.text;
    final severity = alarm.severity.toJson();
    final color = !alarm.active
        ? colors.secondary
        : severity == 'critical'
        ? colors.alertText
        : severity == 'info'
        ? colors.primaryText
        : colors.warning;
    final acknowledged = alarm.acknowledgedAt;
    final card = AppCard(
      key: ValueKey('alarm.${alarm.id}'),
      onTap: widget.onOpen,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        spacing: AppSpacing.xxs,
        children: [
          Row(
            spacing: AppSpacing.xs,
            children: [
              AppIcon(AppIcons.alert, color: color),
              Expanded(
                child: Text(
                  widget.showDevice
                      ? '${strings.severity(severity)} · ${alarm.deviceName}'
                      : strings.severity(severity),
                  style: text.small.copyWith(
                    color: color,
                    fontWeight: FontWeight.w600,
                  ),
                ),
              ),
            ],
          ),
          Text(alarmMessage(context, alarm), style: text.row),
          Text(
            alarm.clearedAt == null
                ? strings.since(formats.dateTime(alarm.firstAt))
                : strings.cleared(
                    formats.dateTime(alarm.firstAt),
                    formats.dateTime(alarm.clearedAt!),
                  ),
            style: text.small,
          ),
          if (acknowledged != null)
            Text(switch (alarm.acknowledgedBy?.toJson()) {
              'user' => strings.acknowledgedByUser(
                formats.dateTime(acknowledged),
              ),
              'operator' => strings.acknowledgedByStaff(
                formats.dateTime(acknowledged),
              ),
              _ => strings.acknowledged,
            }, style: text.small)
          else if (widget.canAcknowledge)
            Align(
              alignment: AlignmentDirectional.centerEnd,
              child: TextLink(
                key: ValueKey('alarm.ack.${alarm.id}'),
                label: strings.acknowledge,
                onPressed: _busy ? null : () => unawaited(_acknowledge()),
              ),
            ),
        ],
      ),
    );
    if (!widget.highlighted) return card;
    return Semantics(
      container: true,
      selected: true,
      label: strings.fromNotification,
      child: DecoratedBox(
        key: const Key('alarm.highlighted'),
        position: DecorationPosition.foreground,
        decoration: BoxDecoration(
          border: Border.all(color: colors.primary, width: 2),
          borderRadius: BorderRadius.circular(AppRadii.card),
        ),
        child: card,
      ),
    );
  }
}
