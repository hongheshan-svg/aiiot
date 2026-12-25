import 'package:material_ui/material_ui.dart';

import '../errors/error_messages.dart';
import '../i18n/core_strings.dart';

/// A centred picture, title, explanation and action, for empty and error states.
class MessageView extends StatelessWidget {
  const MessageView({
    required this.title,
    this.image,
    this.message,
    this.action,
    super.key,
  });

  final Widget? image;
  final String title;
  final String? message;
  final Widget? action;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(32),
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 360),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              if (image case final image?) ...[
                image,
                const SizedBox(height: 24),
              ],
              Text(
                title,
                style: theme.textTheme.titleLarge,
                textAlign: TextAlign.center,
              ),
              if (message case final message?) ...[
                const SizedBox(height: 8),
                Text(
                  message,
                  style: theme.textTheme.bodyMedium?.copyWith(
                    color: theme.colorScheme.onSurfaceVariant,
                  ),
                  textAlign: TextAlign.center,
                ),
              ],
              if (action case final action?) ...[
                const SizedBox(height: 24),
                action,
              ],
            ],
          ),
        ),
      ),
    );
  }
}

/// [MessageView] for a failed load, with a retry button.
class ErrorView extends StatelessWidget {
  const ErrorView({required this.error, required this.onRetry, super.key});

  final Object error;
  final VoidCallback onRetry;

  @override
  Widget build(BuildContext context) {
    final strings = CoreStrings.of(context);
    return MessageView(
      image: Icon(
        Icons.cloud_off_rounded,
        size: 56,
        color: Theme.of(context).colorScheme.outline,
      ),
      title: strings.loadFailed,
      message: errorMessage(context, error),
      action: FilledButton.tonal(
        onPressed: onRetry,
        child: Text(strings.retry),
      ),
    );
  }
}

/// Shows a short message at the bottom, replacing the previous one.
void showMessage(BuildContext context, String message) =>
    ScaffoldMessenger.of(context)
      ..hideCurrentSnackBar()
      ..showSnackBar(SnackBar(content: Text(message)));

/// [showMessage] with the localised text of [error].
void showError(BuildContext context, Object error) =>
    showMessage(context, errorMessage(context, error));
