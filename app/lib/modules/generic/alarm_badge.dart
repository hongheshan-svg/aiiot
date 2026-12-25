import 'package:material_ui/material_ui.dart';

import '../../core/theme/tokens.dart';
import '../../core/widgets/app_icons.dart';
import '../../features/alarms/alarms_strings.dart';

/// How many alarms are going on, coloured by the worst of them.
class AlarmBadge extends StatelessWidget {
  const AlarmBadge({required this.count, required this.severity, super.key});

  final int count;

  /// `info`, `warning` or `critical`.
  final String? severity;

  @override
  Widget build(BuildContext context) {
    final colors = context.colors;
    final critical = severity == 'critical';
    final color = critical ? colors.alertText : colors.warning;
    final strings = AlarmsStrings.of(context);
    return Semantics(
      label: '${strings.active} ${strings.severity(severity ?? '')} $count',
      excludeSemantics: true,
      child: Container(
        padding: const EdgeInsets.symmetric(
          horizontal: AppSpacing.xs,
          vertical: AppSpacing.xxs,
        ),
        decoration: BoxDecoration(
          color: critical ? colors.alertTint : colors.warningTint,
          borderRadius: BorderRadius.circular(AppRadii.banner),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          spacing: AppSpacing.xxs,
          children: [
            AppIcon(AppIcons.alert, size: 16, color: color),
            Text(
              '$count',
              style: context.text.small.copyWith(
                color: color,
                fontWeight: FontWeight.w600,
              ),
            ),
          ],
        ),
      ),
    );
  }
}
