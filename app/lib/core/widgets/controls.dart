// Segmented choice, switch, slider and the two kinds of tick.

import 'package:material_ui/material_ui.dart';

import '../theme/tokens.dart';
import 'app_icons.dart';

/// A choice between a few short options.
class SegmentedControl<T extends Object> extends StatelessWidget {
  const SegmentedControl({
    required this.segments,
    required this.selected,
    required this.onChanged,
    super.key,
  });

  /// Values and their labels, in order.
  final Map<T, String> segments;
  final T selected;
  final ValueChanged<T> onChanged;

  @override
  Widget build(BuildContext context) {
    final colors = context.colors;
    final index = segments.keys.toList().indexOf(selected);
    final count = segments.length;
    return Container(
      height: 44,
      padding: const EdgeInsets.all(3),
      decoration: BoxDecoration(
        color: colors.segmentTrack,
        borderRadius: BorderRadius.circular(AppRadii.segment),
      ),
      child: Stack(
        children: [
          AnimatedAlign(
            duration: AppMotion.toggle,
            alignment: AlignmentDirectional(
              count < 2 ? 0 : -1 + 2 * index / (count - 1),
              0,
            ),
            child: FractionallySizedBox(
              widthFactor: 1 / count,
              heightFactor: 1,
              child: DecoratedBox(
                decoration: BoxDecoration(
                  color: colors.isDark ? colors.switchOff : colors.surface,
                  borderRadius: BorderRadius.circular(AppRadii.segmentThumb),
                  boxShadow: colors.roundShadow,
                ),
              ),
            ),
          ),
          Row(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              for (final MapEntry(:key, :value) in segments.entries)
                Expanded(
                  child: Semantics(
                    button: true,
                    selected: key == selected,
                    child: GestureDetector(
                      key: ValueKey(
                        'segment.${key is Enum ? (key as Enum).name : key}',
                      ),
                      behavior: HitTestBehavior.opaque,
                      onTap: () => onChanged(key),
                      child: Padding(
                        padding: const EdgeInsets.symmetric(horizontal: 3),
                        // Shrinks a long translation instead of cutting it.
                        child: FittedBox(
                          fit: BoxFit.scaleDown,
                          child: Text(
                            value,
                            maxLines: 1,
                            style: context.text.body.copyWith(
                              color: key == selected ? colors.ink : null,
                              fontWeight: key == selected
                                  ? FontWeight.w600
                                  : null,
                            ),
                          ),
                        ),
                      ),
                    ),
                  ),
                ),
            ],
          ),
        ],
      ),
    );
  }
}

class AppSwitch extends StatelessWidget {
  const AppSwitch({
    required this.value,
    required this.onChanged,
    this.semanticLabel,
    super.key,
  });

  final bool value;

  /// Null disables the switch.
  final ValueChanged<bool>? onChanged;
  final String? semanticLabel;

  @override
  Widget build(BuildContext context) {
    final colors = context.colors;
    final onChanged = this.onChanged;
    void toggle() => onChanged?.call(!value);
    return Semantics(
      toggled: value,
      enabled: onChanged != null,
      label: semanticLabel,
      onTap: onChanged == null ? null : toggle,
      child: FocusableActionDetector(
        enabled: onChanged != null,
        actions: {
          ActivateIntent: CallbackAction<ActivateIntent>(
            onInvoke: (_) => toggle(),
          ),
        },
        child: GestureDetector(
          excludeFromSemantics: true,
          behavior: HitTestBehavior.opaque,
          onTap: onChanged == null ? null : toggle,
          child: SizedBox(
            height: AppSizes.touch,
            child: Center(
              child: Opacity(
                opacity: onChanged == null ? 0.5 : 1,
                child: AnimatedContainer(
                  duration: AppMotion.toggle,
                  width: 51,
                  height: 31,
                  padding: const EdgeInsets.all(2),
                  alignment: value
                      ? AlignmentDirectional.centerEnd
                      : AlignmentDirectional.centerStart,
                  decoration: BoxDecoration(
                    color: value ? colors.primary : colors.switchOff,
                    borderRadius: BorderRadius.circular(16),
                  ),
                  child: Container(
                    width: 27,
                    height: 27,
                    decoration: BoxDecoration(
                      shape: BoxShape.circle,
                      color: colors.thumb,
                      boxShadow: colors.roundShadow,
                    ),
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

/// A slider that reports its value only when released. While [value] is null,
/// meaning unknown, there is no knob; one can still be chosen.
class AppSlider extends StatefulWidget {
  const AppSlider({
    required this.value,
    required this.onChangeEnd,
    this.min = 0,
    this.max = 100,
    this.step,
    this.semanticLabel,
    super.key,
  });

  final double? value;

  /// Null disables the slider.
  final ValueChanged<double>? onChangeEnd;
  final double min;
  final double max;
  final double? step;
  final String? semanticLabel;

  @override
  State<AppSlider> createState() => _AppSliderState();
}

class _AppSliderState extends State<AppSlider> {
  double? _dragged;

  @override
  Widget build(BuildContext context) {
    final colors = context.colors;
    final value = _dragged ?? widget.value;
    final onChangeEnd = widget.onChangeEnd;
    final step = widget.step;
    final enabled = onChangeEnd != null;
    final slider = SliderTheme(
      data: SliderThemeData(
        trackHeight: 5,
        activeTrackColor: colors.primary,
        inactiveTrackColor: colors.disabledFill,
        disabledActiveTrackColor: colors.faint,
        disabledInactiveTrackColor: colors.disabledFill,
        thumbColor: colors.thumb,
        disabledThumbColor: colors.thumb,
        thumbShape: value == null
            ? SliderComponentShape.noThumb
            : const RoundSliderThumbShape(
                enabledThumbRadius: 11,
                disabledThumbRadius: 11,
                elevation: 3,
              ),
        overlayShape: const RoundSliderOverlayShape(overlayRadius: 14),
        tickMarkShape: SliderTickMarkShape.noTickMark,
      ),
      child: Slider(
        value: (value ?? widget.min).clamp(widget.min, widget.max),
        min: widget.min,
        max: widget.max,
        divisions: step == null || step <= 0
            ? null
            : ((widget.max - widget.min) / step).round().clamp(1, 1000),
        onChanged: enabled ? (next) => setState(() => _dragged = next) : null,
        onChangeEnd: enabled
            ? (next) {
                setState(() => _dragged = null);
                onChangeEnd(next);
              }
            : null,
      ),
    );
    final label = widget.semanticLabel;
    return label == null
        ? slider
        : Semantics(container: true, label: label, child: slider);
  }
}

/// The square tick of the agreement rows.
class AppCheckbox extends StatelessWidget {
  const AppCheckbox({
    required this.value,
    required this.onChanged,
    required this.semanticLabel,
    super.key,
  });

  final bool value;
  final ValueChanged<bool> onChanged;
  final String semanticLabel;

  @override
  Widget build(BuildContext context) => _Tick(
    value: value,
    onChanged: onChanged,
    semanticLabel: semanticLabel,
    size: 20,
    radius: BorderRadius.circular(AppRadii.checkbox),
  );
}

/// The round tick used within pages. Without [onChanged] it only shows the
/// state, for a row that handles the tap itself.
class RoundCheck extends StatelessWidget {
  const RoundCheck({
    required this.value,
    this.onChanged,
    this.semanticLabel,
    super.key,
  });

  final bool value;
  final ValueChanged<bool>? onChanged;
  final String? semanticLabel;

  @override
  Widget build(BuildContext context) => _Tick(
    value: value,
    onChanged: onChanged,
    semanticLabel: semanticLabel,
    size: 24,
    radius: BorderRadius.circular(12),
  );
}

class _Tick extends StatelessWidget {
  const _Tick({
    required this.value,
    required this.onChanged,
    required this.semanticLabel,
    required this.size,
    required this.radius,
  });

  final bool value;
  final ValueChanged<bool>? onChanged;
  final String? semanticLabel;
  final double size;
  final BorderRadius radius;

  @override
  Widget build(BuildContext context) {
    final colors = context.colors;
    final onChanged = this.onChanged;
    final box = AnimatedContainer(
      duration: AppMotion.toggle,
      width: size,
      height: size,
      alignment: Alignment.center,
      decoration: BoxDecoration(
        color: value ? colors.primary : Colors.transparent,
        borderRadius: radius,
        border: Border.all(
          width: 1.5,
          color: value ? colors.primary : colors.faint,
        ),
      ),
      child: value
          ? AppIcon(AppIcons.check, size: size * 0.7, color: colors.onPrimary)
          : null,
    );
    if (onChanged == null) {
      return Semantics(checked: value, label: semanticLabel, child: box);
    }
    return Semantics(
      // A node of its own, so that it does not take in its neighbours.
      container: true,
      checked: value,
      label: semanticLabel,
      onTap: () => onChanged(!value),
      child: InkResponse(
        excludeFromSemantics: true,
        onTap: () => onChanged(!value),
        child: SizedBox.square(dimension: 40, child: Center(child: box)),
      ),
    );
  }
}

/// A [RoundCheck] beside the statement it agrees to; tapping either ticks it.
class CheckRow extends StatelessWidget {
  const CheckRow({
    required this.label,
    required this.value,
    required this.onChanged,
    super.key,
  });

  final String label;
  final bool value;
  final ValueChanged<bool> onChanged;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.symmetric(
      horizontal: AppSpacing.l,
      vertical: AppSpacing.s,
    ),
    child: Row(
      children: [
        RoundCheck(value: value, semanticLabel: label, onChanged: onChanged),
        const SizedBox(width: AppSpacing.xxs),
        Expanded(
          child: GestureDetector(
            onTap: () => onChanged(!value),
            child: ExcludeSemantics(
              child: Text(label, style: context.text.regular),
            ),
          ),
        ),
      ],
    ),
  );
}
