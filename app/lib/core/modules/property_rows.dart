// One row per property of the thing model, by its type.

import 'package:material_ui/material_ui.dart';

import '../api/api.dart';
import '../i18n/core_strings.dart';
import '../i18n/formats.dart';
import '../theme/tokens.dart';
import '../widgets/app_icons.dart';
import '../widgets/buttons.dart';
import '../widgets/cards.dart';
import '../widgets/controls.dart';
import '../widgets/inputs.dart';
import '../widgets/overlays.dart';
import 'device_strings.dart';

(AppIcons, IconTone) propertyLook(String id) => switch (id) {
  'volume' => (AppIcons.volume, IconTone.blue),
  'brightness' => (AppIcons.sun, IconTone.orange),
  'theme' => (AppIcons.moon, IconTone.purple),
  'night_light' => (AppIcons.bulb, IconTone.yellow),
  'battery' => (AppIcons.gauge, IconTone.green),
  'voltage' ||
  'current' ||
  'power' ||
  'energy' => (AppIcons.gauge, IconTone.blue),
  'temperature' => (AppIcons.sun, IconTone.orange),
  'setpoint' => (AppIcons.gear, IconTone.blue),
  'relay' => (AppIcons.power, IconTone.green),
  _ => (AppIcons.gear, IconTone.gray),
};

/// A number with the unit of [property].
String formatAmount(BuildContext context, ThingProperty property, num value) {
  final number = AppFormats.of(context).number(value);
  final unit = property.unit ?? '';
  if (unit.isEmpty) return number;
  return unit == '%' ? '$number%' : '$number $unit';
}

/// A value in words; a dash while unknown or of another type.
String formatValue(
  BuildContext context,
  DeviceStrings strings,
  ThingProperty property,
  Object? value,
) {
  return switch ((property.type, value)) {
    (_, null) => strings.unknownValue,
    (ThingPropertyType.boolean, final bool on) =>
      on ? strings.switchOn : strings.switchOff,
    (ThingPropertyType.choice, _) =>
      property.options
              ?.where((option) => option.value == value)
              .firstOrNull
              ?.name ??
          '$value',
    (_, final num amount) => formatAmount(context, property, amount),
    _ => '$value',
  };
}

class PropertyRow extends StatelessWidget {
  const PropertyRow({
    required this.property,
    required this.value,
    required this.onChanged,
    required this.strings,
    this.note,
    this.showAmount = false,
    super.key,
  });

  /// Writes the number under the name of a property set with a slider, where
  /// the exact value matters.
  final bool showAmount;

  /// The words of the product.
  final DeviceStrings strings;

  final ThingProperty property;

  /// Null while unknown.
  final Object? value;

  /// Null when it cannot be set now.
  final ValueChanged<Object>? onChanged;

  /// Says that the value has not reached the toy yet.
  final String? note;

  @override
  Widget build(BuildContext context) {
    final (icon, tone) = propertyLook(property.id);
    final writable = property.access == ThingPropertyAccess.rw;
    final onChanged = this.onChanged;
    final value = this.value;

    ListRow row({
      String? text,
      Widget? trailing,
      Widget? slider,
      VoidCallback? onTap,
    }) => ListRow(
      title: property.name,
      subtitle: slider != null && showAmount
          ? [formatValue(context, strings, property, value), ?note].join(' · ')
          : note,
      icon: icon,
      tone: tone,
      value: text,
      trailing: trailing,
      slider: slider,
      onTap: onTap,
    );

    final text = formatValue(context, strings, property, value);
    final (min, max) = (property.min, property.max);
    final numeric =
        property.type == ThingPropertyType.integer ||
        property.type == ThingPropertyType.decimal;
    final ranged = numeric && min != null && max != null && min < max;
    if (!writable) {
      return row(
        text: text,
        trailing: ranged && property.widget == 'gauge' && value is num
            ? _Gauge((value - min) / (max - min))
            : null,
      );
    }

    if (ranged && property.widget != 'number') {
      final integer = property.type == ThingPropertyType.integer;
      return row(
        slider: AppSlider(
          value: value is num ? value.toDouble() : null,
          min: min.toDouble(),
          max: max.toDouble(),
          step: property.step?.toDouble() ?? (integer ? 1 : null),
          semanticLabel: property.name,
          onChangeEnd: onChanged == null
              ? null
              : (next) => onChanged(
                  integer ? next.round() : (next * 10).round() / 10,
                ),
        ),
      );
    }
    if (property.type == ThingPropertyType.boolean) {
      return row(
        trailing: AppSwitch(
          value: value == true,
          semanticLabel: property.name,
          onChanged: onChanged,
        ),
      );
    }
    if (property.type == ThingPropertyType.choice) {
      return row(
        text: text,
        onTap: onChanged == null ? null : () => _choose(context, onChanged),
      );
    }
    if (numeric || property.type == ThingPropertyType.text) {
      return row(
        text: text,
        onTap: onChanged == null ? null : () => _type(context, onChanged),
      );
    }
    // Structured values and types added later are only shown.
    return row(text: text);
  }

  Future<void> _choose(
    BuildContext context,
    ValueChanged<Object> onChanged,
  ) async {
    final chosen = await showAppSheet<String>(
      context,
      title: property.name,
      builder: (context) => Column(
        children: [
          for (final option in property.options ?? <ThingPropertyOption>[])
            ListRow(
              title: option.name,
              selected: option.value == value,
              onTap: () => Navigator.of(context).pop(option.value),
            ),
        ],
      ),
    );
    if (chosen != null && chosen != value) onChanged(chosen);
  }

  Future<void> _type(
    BuildContext context,
    ValueChanged<Object> onChanged,
  ) async {
    final entered = await showAppSheet<Object>(
      context,
      title: property.name,
      builder: (_) =>
          _ValueForm(property: property, value: value, strings: strings),
    );
    if (entered != null && entered != value) onChanged(entered);
  }
}

/// Types a number without a range, or a text. Pops with the value.
class _ValueForm extends StatefulWidget {
  const _ValueForm({
    required this.property,
    required this.value,
    required this.strings,
  });

  final DeviceStrings strings;
  final ThingProperty property;
  final Object? value;

  @override
  State<_ValueForm> createState() => _ValueFormState();
}

class _ValueFormState extends State<_ValueForm> {
  late final _input = TextEditingController(text: '${widget.value ?? ''}');
  bool _invalid = false;

  @override
  void dispose() {
    _input.dispose();
    super.dispose();
  }

  void _submit() {
    final text = _input.text.trim();
    final Object? value = switch (widget.property.type) {
      ThingPropertyType.integer => int.tryParse(toHalfWidth(text)),
      ThingPropertyType.decimal => double.tryParse(toHalfWidth(text)),
      _ => _input.text,
    };
    if (value == null) {
      setState(() => _invalid = true);
      return;
    }
    Navigator.of(context).pop(value);
  }

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      LabeledField(
        label: widget.strings.textValueLabel,
        controller: _input,
        keyboardType: widget.property.type == ThingPropertyType.text
            ? null
            : const TextInputType.numberWithOptions(
                signed: true,
                decimal: true,
              ),
        onSubmitted: (_) => _submit(),
      ),
      FormErrorText(_invalid ? widget.strings.fieldInvalid : null),
      Padding(
        padding: const EdgeInsets.symmetric(horizontal: AppSpacing.page),
        child: AppButton(
          label: CoreStrings.of(context).save,
          onPressed: _submit,
        ),
      ),
    ],
  );
}

/// A read-only value within its range.
class _Gauge extends StatelessWidget {
  const _Gauge(this.fraction);

  final double fraction;

  @override
  Widget build(BuildContext context) => ExcludeSemantics(
    child: SizedBox(
      width: 56,
      child: ClipRRect(
        borderRadius: BorderRadius.circular(AppRadii.bar),
        child: LinearProgressIndicator(
          value: fraction.clamp(0, 1),
          minHeight: 6,
          color: context.colors.primary,
          backgroundColor: context.colors.disabledFill,
        ),
      ),
    ),
  );
}
