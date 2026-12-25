import 'package:material_ui/material_ui.dart';

import '../theme/tokens.dart';
import 'app_icons.dart';

/// Shrinks its child while it is pressed: the app's only press feedback.
class PressScale extends StatefulWidget {
  const PressScale({required this.child, this.enabled = true, super.key});

  final Widget child;
  final bool enabled;

  @override
  State<PressScale> createState() => _PressScaleState();
}

class _PressScaleState extends State<PressScale> {
  bool _down = false;

  void _set(bool down) {
    if (mounted && _down != down) setState(() => _down = down);
  }

  @override
  Widget build(BuildContext context) => Listener(
    onPointerDown: widget.enabled ? (_) => _set(true) : null,
    onPointerUp: (_) => _set(false),
    onPointerCancel: (_) => _set(false),
    child: AnimatedScale(
      scale: _down && widget.enabled ? AppMotion.pressedScale : 1,
      duration: AppMotion.press,
      child: widget.child,
    ),
  );
}

enum AppButtonKind {
  /// The main action of a page.
  primary,

  /// Secondary choices and "cancel".
  quiet,

  /// Solid red, to confirm a destructive action in a dialog.
  danger,

  /// Pale red, for a delete action within a page.
  dangerTint,

  /// Red text, for signing out and closing an account.
  dangerText,
}

/// The app's button. It stretches to the width it is given unless [expand] is
/// false, and shows progress and ignores taps while [busy].
class AppButton extends StatelessWidget {
  const AppButton({
    required this.label,
    required this.onPressed,
    this.kind = AppButtonKind.primary,
    this.busy = false,
    this.expand = true,
    super.key,
  });

  final String label;

  /// Null disables the button.
  final VoidCallback? onPressed;
  final AppButtonKind kind;
  final bool busy;
  final bool expand;

  @override
  Widget build(BuildContext context) {
    final colors = context.colors;
    final (fill, ink) = switch (kind) {
      AppButtonKind.primary => (colors.primary, colors.onPrimary),
      AppButtonKind.quiet => (null, colors.secondary),
      AppButtonKind.danger => (colors.danger, colors.onDanger),
      AppButtonKind.dangerTint => (colors.alertTint, colors.alertText),
      AppButtonKind.dangerText => (null, colors.danger),
    };
    final action = busy ? null : onPressed;
    final style = ButtonStyle(
      minimumSize: WidgetStatePropertyAll(
        Size(
          expand ? double.infinity : 64,
          kind == AppButtonKind.dangerText ? AppSizes.touch : AppSizes.button,
        ),
      ),
      padding: const WidgetStatePropertyAll(
        EdgeInsets.symmetric(horizontal: AppSpacing.xl),
      ),
      shape: WidgetStatePropertyAll(
        RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(AppRadii.button),
        ),
      ),
      textStyle: WidgetStatePropertyAll(context.text.button),
      elevation: const WidgetStatePropertyAll(0),
      backgroundColor: WidgetStateProperty.resolveWith((states) {
        if (fill == null) return Colors.transparent;
        // A busy button keeps its colour.
        return states.contains(WidgetState.disabled) && !busy
            ? colors.disabledFill
            : fill;
      }),
      foregroundColor: WidgetStateProperty.resolveWith(
        (states) => states.contains(WidgetState.disabled) && !busy
            ? (fill == null ? colors.faint : colors.secondary)
            : ink,
      ),
    );
    final child = busy
        ? SizedBox.square(
            dimension: 20,
            child: CircularProgressIndicator(
              strokeWidth: 2.4,
              color: ink,
              semanticsLabel: label,
            ),
          )
        : Text(label, textAlign: TextAlign.center);
    return PressScale(
      enabled: action != null,
      child: fill == null
          ? TextButton(onPressed: action, style: style, child: child)
          : FilledButton(onPressed: action, style: style, child: child),
    );
  }
}

/// A link in the primary colour.
class TextLink extends StatelessWidget {
  const TextLink({
    required this.label,
    required this.onPressed,
    this.style,
    super.key,
  });

  final String label;
  final VoidCallback? onPressed;

  /// Size and weight; the colour stays the primary one.
  final TextStyle? style;

  @override
  Widget build(BuildContext context) {
    final colors = context.colors;
    return PressScale(
      enabled: onPressed != null,
      child: TextButton(
        onPressed: onPressed,
        style: TextButton.styleFrom(
          foregroundColor: colors.primaryText,
          disabledForegroundColor: colors.secondary,
          padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 12),
          minimumSize: const Size(0, 44),
          tapTargetSize: MaterialTapTargetSize.shrinkWrap,
          textStyle: style ?? context.text.body,
        ),
        child: Text(label),
      ),
    );
  }
}

/// A round white button holding an icon, with a touch area of at least 48.
class RoundIconButton extends StatelessWidget {
  const RoundIconButton({
    required this.icon,
    required this.label,
    required this.onPressed,
    this.size = AppSizes.roundButton,
    this.iconColor,
    this.solid = false,
    super.key,
  });

  final AppIcons icon;

  /// Read by screen readers and shown as a tooltip.
  final String label;
  final VoidCallback? onPressed;
  final double size;
  final Color? iconColor;

  /// Fully opaque instead of 85%.
  final bool solid;

  @override
  Widget build(BuildContext context) {
    final colors = context.colors;
    final touch = size > AppSizes.touch ? size : AppSizes.touch;
    return Semantics(
      button: true,
      enabled: onPressed != null,
      label: label,
      excludeSemantics: true,
      onTap: onPressed,
      child: Tooltip(
        message: label,
        child: PressScale(
          enabled: onPressed != null,
          child: InkResponse(
            onTap: onPressed,
            radius: touch / 2,
            child: SizedBox.square(
              dimension: touch,
              child: Center(
                child: Container(
                  width: size,
                  height: size,
                  alignment: Alignment.center,
                  decoration: BoxDecoration(
                    shape: BoxShape.circle,
                    color: colors.glass(solid ? 1 : 0.85),
                    boxShadow: colors.roundShadow,
                  ),
                  child: AppIcon(
                    icon,
                    color: onPressed == null
                        ? colors.faint
                        : iconColor ?? colors.ink,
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
