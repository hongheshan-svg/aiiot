import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../config/app_config.dart';
import '../i18n/core_strings.dart';

/// Hints for trying the app against the fake backend. Invisible in http mode.
class DevBanner extends ConsumerWidget {
  const DevBanner({
    required this.text,
    this.actionLabel,
    this.onAction,
    super.key,
  });

  final String text;
  final String? actionLabel;
  final VoidCallback? onAction;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    if (!ref.watch(appConfigProvider).isFake) return const SizedBox.shrink();
    final theme = Theme.of(context);
    final color = theme.colorScheme.onTertiaryContainer;
    return Container(
      padding: const EdgeInsets.fromLTRB(16, 12, 16, 12),
      decoration: BoxDecoration(
        color: theme.colorScheme.tertiaryContainer,
        borderRadius: BorderRadius.circular(16),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            CoreStrings.of(context).developmentPreview,
            style: theme.textTheme.labelLarge?.copyWith(color: color),
          ),
          const SizedBox(height: 2),
          Text(text, style: theme.textTheme.bodySmall?.copyWith(color: color)),
          if (actionLabel case final label?)
            TextButton(
              onPressed: onAction,
              style: TextButton.styleFrom(
                foregroundColor: color,
                padding: EdgeInsets.zero,
              ),
              child: Text(label),
            ),
        ],
      ),
    );
  }
}
