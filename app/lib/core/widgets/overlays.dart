// Floating messages, confirmation dialogs and bottom sheets.

import 'dart:async';

import 'package:material_ui/material_ui.dart';

import '../errors/error_messages.dart';
import '../i18n/core_strings.dart';
import '../theme/tokens.dart';
import 'buttons.dart';

/// The message on screen in each overlay.
final _toasts = Expando<OverlayEntry>();

/// Shows a short message near the bottom, replacing the previous one. It floats
/// above sheets and dialogs, and survives a change of page.
void showMessage(BuildContext context, String message) =>
    showMessageOn(Overlay.of(context, rootOverlay: true), message);

/// [showMessage] with the localised text of [error].
void showError(BuildContext context, Object error) =>
    showMessage(context, errorMessage(context, error));

/// [showMessage] for code whose page may be gone when the message is due: take
/// the root overlay before waiting.
void showMessageOn(OverlayState overlay, String message) {
  if (!overlay.mounted) return;
  _toasts[overlay]?.remove();
  late final OverlayEntry entry;
  entry = OverlayEntry(
    builder: (_) => _Toast(
      message: message,
      onDone: () {
        if (_toasts[overlay] != entry) return;
        _toasts[overlay] = null;
        entry.remove();
      },
    ),
  );
  _toasts[overlay] = entry;
  overlay.insert(entry);
}

const double _toastClearance = 80;

class _Toast extends StatefulWidget {
  const _Toast({required this.message, required this.onDone});

  final String message;
  final VoidCallback onDone;

  @override
  State<_Toast> createState() => _ToastState();
}

class _ToastState extends State<_Toast> {
  Timer? _timer;

  @override
  void initState() {
    super.initState();
    _timer = Timer(
      widget.message.characters.length > 30
          ? const Duration(seconds: 4)
          : const Duration(milliseconds: 2200),
      widget.onDone,
    );
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final colors = context.colors;
    final media = MediaQuery.of(context);
    final keyboard = media.viewInsets.bottom;
    return Positioned(
      left: 32,
      right: 32,
      // High enough to clear the tab bar and a page's bottom button.
      bottom:
          (keyboard > 0 ? keyboard : media.padding.bottom) + _toastClearance,
      child: IgnorePointer(
        child: Center(
          child: Semantics(
            liveRegion: true,
            child: DecoratedBox(
              decoration: BoxDecoration(
                color: colors.toastBackground,
                borderRadius: BorderRadius.circular(AppRadii.toast),
              ),
              child: Padding(
                padding: const EdgeInsets.symmetric(
                  horizontal: AppSpacing.l,
                  vertical: AppSpacing.ml,
                ),
                child: Text(
                  widget.message,
                  textAlign: TextAlign.center,
                  style: context.text.regular.copyWith(
                    color: colors.onToast,
                    decoration: TextDecoration.none,
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

/// Asks before doing something. True when the user confirms.
///
/// A [destructive] confirmation is red; give it a [confirmLabel] naming the
/// action, such as "delete".
Future<bool> showConfirmDialog(
  BuildContext context, {
  required String title,
  String? message,
  String? confirmLabel,
  String? cancelLabel,
  bool destructive = false,
  // For a label too long for half the dialog: the buttons go on top of each
  // other, the confirming one first.
  bool stacked = false,
}) async {
  final strings = CoreStrings.of(context);
  final confirmed = await showDialog<bool>(
    context: context,
    barrierColor: context.colors.mask,
    builder: (context) => Dialog(
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 360),
        child: SingleChildScrollView(
          padding: const EdgeInsets.fromLTRB(20, 24, 20, 16),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Semantics(
                header: true,
                child: Text(
                  title,
                  style: context.text.navTitle,
                  textAlign: TextAlign.center,
                ),
              ),
              if (message != null) ...[
                const SizedBox(height: AppSpacing.xs),
                Text(
                  message,
                  style: context.text.regular,
                  textAlign: TextAlign.center,
                ),
              ],
              const SizedBox(height: AppSpacing.xl),
              _DialogButtons(
                stacked: stacked,
                cancel: AppButton(
                  key: const Key('dialog.cancel'),
                  label: cancelLabel ?? strings.cancel,
                  kind: AppButtonKind.quiet,
                  onPressed: () => Navigator.of(context).pop(false),
                ),
                confirm: AppButton(
                  key: const Key('dialog.confirm'),
                  label: confirmLabel ?? strings.confirm,
                  kind: destructive
                      ? AppButtonKind.danger
                      : AppButtonKind.primary,
                  onPressed: () => Navigator.of(context).pop(true),
                ),
              ),
            ],
          ),
        ),
      ),
    ),
  );
  return confirmed ?? false;
}

class _DialogButtons extends StatelessWidget {
  const _DialogButtons({
    required this.stacked,
    required this.cancel,
    required this.confirm,
  });

  final bool stacked;
  final Widget cancel;
  final Widget confirm;

  @override
  Widget build(BuildContext context) => stacked
      ? Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          spacing: AppSpacing.xs,
          children: [confirm, cancel],
        )
      : Row(
          spacing: AppSpacing.xs,
          children: [
            Expanded(child: cancel),
            Expanded(child: confirm),
          ],
        );
}

/// A panel from the bottom with a title, at most 80% of the screen high. Its
/// content scrolls and stays above the keyboard. Completes with what the
/// content pops.
Future<T?> showAppSheet<T>(
  BuildContext context, {
  required String title,
  required WidgetBuilder builder,
}) => showModalBottomSheet<T>(
  context: context,
  useRootNavigator: true,
  isScrollControlled: true,
  useSafeArea: true,
  barrierColor: context.colors.mask,
  sheetAnimationStyle: const AnimationStyle(duration: AppMotion.sheet),
  builder: (context) => Padding(
    padding: EdgeInsets.only(bottom: MediaQuery.viewInsetsOf(context).bottom),
    child: ConstrainedBox(
      constraints: BoxConstraints(
        maxHeight: MediaQuery.sizeOf(context).height * 0.8,
      ),
      child: SafeArea(
        top: false,
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Padding(
              padding: const EdgeInsets.fromLTRB(20, 20, 20, 8),
              child: Semantics(
                header: true,
                child: Text(title, style: context.text.section),
              ),
            ),
            Flexible(
              child: SingleChildScrollView(
                padding: const EdgeInsets.only(bottom: AppSpacing.m),
                child: builder(context),
              ),
            ),
          ],
        ),
      ),
    ),
  ),
);
