// The arguments of a service, built from its JSON Schema.

import 'package:material_ui/material_ui.dart';

import '../../../core/i18n/formats.dart';
import '../../../core/modules/device_strings.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/buttons.dart';
import '../../../core/widgets/cards.dart';
import '../../../core/widgets/controls.dart';
import '../../../core/widgets/inputs.dart';

/// One argument the app knows how to ask for.
class ServiceArgument {
  const ServiceArgument({
    required this.name,
    required this.label,
    required this.type,
    required this.required,
    this.choices,
    this.min,
    this.max,
  });

  final String name;
  final String label;

  /// `boolean`, `integer`, `number` or `string`.
  final String type;
  final bool required;
  final List<Object>? choices;
  final num? min;
  final num? max;

  /// The arguments of [schema], or null when it needs something the app cannot
  /// ask for, such as an object or a list.
  static List<ServiceArgument>? parse(Map<String, dynamic> schema) {
    final Object? properties = schema['properties'];
    final Object? list = schema['required'];
    final needed = list is List ? list.whereType<String>().toSet() : <String>{};
    if (properties is! Map) return needed.isEmpty ? const [] : null;
    final arguments = <ServiceArgument>[];
    for (final MapEntry(:key, :value) in properties.entries) {
      final name = '$key';
      final Object? type = value is Map ? value['type'] : null;
      if (type case 'boolean' || 'integer' || 'number' || 'string') {
        final spec = value as Map;
        final Object? choices = spec['enum'];
        final Object? title = spec['title'] ?? spec['description'];
        final Object? min = spec['minimum'];
        final Object? max = spec['maximum'];
        arguments.add(
          ServiceArgument(
            name: name,
            label: title is String ? title : name,
            type: type! as String,
            required: needed.contains(name),
            choices: choices is List
                ? choices.whereType<Object>().toList()
                : null,
            min: min is num ? min : null,
            max: max is num ? max : null,
          ),
        );
      } else if (needed.contains(name)) {
        return null;
      }
    }
    return needed.every((name) => arguments.any((a) => a.name == name))
        ? arguments
        : null;
  }
}

/// Asks for the arguments and pops with them. Optional ones left alone are not
/// sent.
class ServiceForm extends StatefulWidget {
  const ServiceForm({
    required this.arguments,
    required this.strings,
    this.labels = const {},
    super.key,
  });

  final List<ServiceArgument> arguments;
  final DeviceStrings strings;

  /// Better names by argument, from the thing model's properties.
  final Map<String, ({String name, Map<Object, String> choices})> labels;

  @override
  State<ServiceForm> createState() => _ServiceFormState();
}

class _ServiceFormState extends State<ServiceForm> {
  final Map<String, Object> _values = {};
  final Map<String, TextEditingController> _inputs = {};
  Map<String, FormError> _errors = const {};

  @override
  void initState() {
    super.initState();
    for (final argument in widget.arguments) {
      if (argument.choices != null) continue;
      if (argument.type == 'boolean') {
        if (argument.required) _values[argument.name] = false;
      } else {
        _inputs[argument.name] = TextEditingController();
      }
    }
  }

  @override
  void dispose() {
    for (final input in _inputs.values) {
      input.dispose();
    }
    super.dispose();
  }

  void _submit() {
    final values = <String, Object?>{..._values};
    final errors = <String, FormError>{};
    for (final argument in widget.arguments) {
      final input = _inputs[argument.name];
      final text = input?.text.trim() ?? '';
      if (input != null && text.isNotEmpty) {
        final Object? value = switch (argument.type) {
          'integer' => int.tryParse(toHalfWidth(text)),
          'number' => double.tryParse(toHalfWidth(text)),
          _ => input.text,
        };
        if (value == null ||
            (value is num &&
                (value < (argument.min ?? value) ||
                    value > (argument.max ?? value)))) {
          errors[argument.name] = (_) => widget.strings.fieldInvalid;
        } else {
          values[argument.name] = value;
        }
      }
      if (argument.required &&
          !values.containsKey(argument.name) &&
          !errors.containsKey(argument.name)) {
        errors[argument.name] = (_) => widget.strings.fieldRequired;
      }
    }
    if (errors.isNotEmpty) {
      setState(() => _errors = errors);
      return;
    }
    Navigator.of(context).pop(values);
  }

  Widget _field(ServiceArgument argument) {
    final strings = widget.strings;
    final formats = AppFormats.of(context);
    final known = widget.labels[argument.name];
    final label = known?.name ?? argument.label;
    final choices =
        argument.choices ??
        (argument.type == 'boolean' && !argument.required
            ? const <Object>[true, false]
            : null);
    if (choices != null) {
      return Column(
        children: [
          const SizedBox(height: AppSpacing.m),
          GroupCard(
            dividerIndent: AppSpacing.ml,
            children: [
              ListRow(title: label),
              for (final choice in choices)
                ListRow(
                  title: choice is bool
                      ? (choice ? strings.switchOn : strings.switchOff)
                      : known?.choices[choice] ?? '$choice',
                  selected: _values[argument.name] == choice,
                  onTap: () => setState(() => _values[argument.name] = choice),
                ),
            ],
          ),
        ],
      );
    }
    if (argument.type == 'boolean') {
      return Column(
        children: [
          const SizedBox(height: AppSpacing.m),
          GroupCard(
            children: [
              ListRow(
                title: label,
                trailing: AppSwitch(
                  value: _values[argument.name] == true,
                  semanticLabel: label,
                  onChanged: (on) =>
                      setState(() => _values[argument.name] = on),
                ),
              ),
            ],
          ),
        ],
      );
    }
    final numeric = argument.type != 'string';
    final (min, max) = (argument.min, argument.max);
    return LabeledField(
      key: ValueKey('service.argument.${argument.name}'),
      label: label,
      controller: _inputs[argument.name]!,
      hint: min != null && max != null
          ? strings.rangeHint(formats.number(min), formats.number(max))
          : null,
      keyboardType: numeric
          ? const TextInputType.numberWithOptions(signed: true, decimal: true)
          : null,
    );
  }

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      for (final argument in widget.arguments) ...[
        _field(argument),
        if (_errors[argument.name] case final message?)
          FormErrorText(message(context)),
      ],
      Padding(
        padding: const EdgeInsets.fromLTRB(
          AppSpacing.page,
          AppSpacing.l,
          AppSpacing.page,
          0,
        ),
        child: AppButton(
          key: const Key('service.run'),
          label: widget.strings.run,
          onPressed: _submit,
        ),
      ),
    ],
  );
}
