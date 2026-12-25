import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../config/app_config.dart';
import '../i18n/core_strings.dart';
import '../theme/tokens.dart';
import 'buttons.dart';
import 'cards.dart';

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
    final style = context.text.tiny.copyWith(color: context.colors.warning);
    return AppCard(
      margin: const EdgeInsets.all(AppSpacing.page),
      color: context.colors.warningTint,
      radius: AppRadii.banner,
      shadow: false,
      padding: const EdgeInsets.all(AppSpacing.m),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(
            CoreStrings.of(context).developmentPreview,
            style: style.copyWith(fontWeight: FontWeight.w600),
          ),
          Text(text, style: style),
          if (actionLabel case final label?)
            Align(
              alignment: AlignmentDirectional.centerStart,
              child: TextLink(
                label: label,
                style: context.text.small,
                onPressed: onAction,
              ),
            ),
        ],
      ),
    );
  }
}
