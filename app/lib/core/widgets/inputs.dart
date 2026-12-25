// Form cards, fields and the message below them. None of them draws a border
// around the text: the white card is the field.

import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../i18n/core_strings.dart';
import '../theme/tokens.dart';
import 'app_icons.dart';
import 'buttons.dart';
import 'cards.dart';

/// Off in the on-device suite (tool/phone.sh): the phone's offer to save a
/// password covers the app, and nobody is there to answer it.
const _autofill = bool.fromEnvironment('AIIOT_AUTOFILL', defaultValue: true);

/// Turns full-width letters, digits, punctuation and spaces into half-width.
String toHalfWidth(String text) => String.fromCharCodes([
  for (final unit in text.codeUnits)
    if (unit >= 0xFF01 && unit <= 0xFF5E)
      unit - 0xFEE0
    else if (unit == 0x3000)
      0x20
    else
      unit,
]);

/// [toHalfWidth] while typing. Not for passwords.
class HalfWidthFormatter extends TextInputFormatter {
  const HalfWidthFormatter();

  @override
  TextEditingValue formatEditUpdate(
    TextEditingValue oldValue,
    TextEditingValue newValue,
  ) => newValue.copyWith(text: toHalfWidth(newValue.text));
}

InputDecoration _bare(BuildContext context, String? hint) =>
    InputDecoration.collapsed(
      hintText: hint,
      hintStyle: context.text.input.copyWith(color: context.colors.muted),
    );

/// Several inputs in one card, one per row, separated by hairlines.
class FormCard extends StatelessWidget {
  const FormCard({required this.children, super.key});

  /// Usually [FormInputRow]s and [PasswordInputRow]s.
  final List<Widget> children;

  @override
  Widget build(BuildContext context) => AppCard(
    padding: const EdgeInsets.symmetric(horizontal: AppSpacing.l),
    child: Column(
      children: [
        for (final (index, child) in children.indexed) ...[
          if (index > 0) const Divider(height: 0.5, thickness: 0.5),
          child,
        ],
      ],
    ),
  );
}

/// One input of a [FormCard]. The [hint] is also its accessible name.
class FormInputRow extends StatelessWidget {
  const FormInputRow({
    required this.controller,
    required this.hint,
    this.icon,
    this.prefix,
    this.prefixLabel,
    this.onPrefixTap,
    this.trailing,
    this.obscure = false,
    this.enabled = true,
    this.keyboardType,
    this.textInputAction,
    this.autofillHints,
    this.inputFormatters,
    this.onSubmitted,
    super.key,
  });

  final TextEditingController controller;
  final String hint;
  final AppIcons? icon;

  /// Text before the input, such as a calling code.
  final String? prefix;

  /// What the prefix is, for screen readers.
  final String? prefixLabel;

  /// Makes the prefix a button that opens its choices.
  final VoidCallback? onPrefixTap;

  /// An action on the right.
  final Widget? trailing;
  final bool obscure;
  final bool enabled;
  final TextInputType? keyboardType;
  final TextInputAction? textInputAction;
  final Iterable<String>? autofillHints;
  final List<TextInputFormatter>? inputFormatters;
  final ValueChanged<String>? onSubmitted;

  @override
  Widget build(BuildContext context) => ConstrainedBox(
    constraints: const BoxConstraints(minHeight: AppSizes.formRow),
    child: Row(
      children: [
        if (icon case final icon?) ...[
          AppIcon(icon, color: context.colors.secondary),
          const SizedBox(width: AppSpacing.m),
        ],
        if (prefix case final prefix?) ...[
          if (onPrefixTap == null)
            Text(prefix, style: context.text.input)
          else
            _PrefixButton(
              prefix: prefix,
              label: prefixLabel,
              onTap: onPrefixTap!,
            ),
          const SizedBox(width: AppSpacing.m),
        ],
        Expanded(
          child: TextFormField(
            controller: controller,
            obscureText: obscure,
            enabled: enabled,
            keyboardType: keyboardType,
            textInputAction: textInputAction,
            autofillHints: _autofill ? autofillHints : null,
            inputFormatters: inputFormatters,
            autocorrect: false,
            enableSuggestions: false,
            style: context.text.input,
            decoration: _bare(context, hint),
            onFieldSubmitted: onSubmitted,
          ),
        ),
        ?trailing,
      ],
    ),
  );
}

class _PrefixButton extends StatelessWidget {
  const _PrefixButton({
    required this.prefix,
    required this.label,
    required this.onTap,
  });

  final String prefix;
  final String? label;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => Semantics(
    button: true,
    label: label == null ? prefix : '$label $prefix',
    excludeSemantics: true,
    onTap: onTap,
    child: InkWell(
      onTap: onTap,
      child: ConstrainedBox(
        constraints: const BoxConstraints(minHeight: AppSizes.touch),
        child: Row(
          spacing: AppSpacing.xxs,
          children: [
            Text(prefix, style: context.text.input),
            // The chevron turned downwards, whatever the direction of text.
            Directionality(
              textDirection: TextDirection.ltr,
              child: RotatedBox(
                quarterTurns: 1,
                child: AppIcon(
                  AppIcons.next,
                  size: AppSizes.chevron,
                  color: context.colors.faint,
                ),
              ),
            ),
          ],
        ),
      ),
    ),
  );
}

/// A [FormInputRow] for a password, with a link revealing the text.
class PasswordInputRow extends StatefulWidget {
  const PasswordInputRow({
    required this.controller,
    required this.hint,
    this.icon,
    this.isNew = false,
    this.textInputAction,
    this.onSubmitted,
    super.key,
  });

  final TextEditingController controller;
  final String hint;
  final AppIcons? icon;

  /// Asks the password manager to offer a new one.
  final bool isNew;
  final TextInputAction? textInputAction;
  final ValueChanged<String>? onSubmitted;

  @override
  State<PasswordInputRow> createState() => _PasswordInputRowState();
}

class _PasswordInputRowState extends State<PasswordInputRow> {
  bool _hidden = true;

  @override
  Widget build(BuildContext context) {
    final strings = CoreStrings.of(context);
    return FormInputRow(
      controller: widget.controller,
      hint: widget.hint,
      icon: widget.icon,
      obscure: _hidden,
      textInputAction: widget.textInputAction,
      onSubmitted: widget.onSubmitted,
      autofillHints: [
        if (widget.isNew) AutofillHints.newPassword else AutofillHints.password,
      ],
      trailing: TextLink(
        label: _hidden ? strings.show : strings.hide,
        onPressed: () => setState(() => _hidden = !_hidden),
      ),
    );
  }
}

/// A card holding one input below its label. Multi-line fields grow with their
/// text.
class LabeledField extends StatelessWidget {
  const LabeledField({
    required this.label,
    required this.controller,
    this.hint,
    this.minLines = 1,
    this.maxLines = 1,
    this.maxLength,
    this.enabled = true,
    this.keyboardType,
    this.textInputAction,
    this.onChanged,
    this.onSubmitted,
    super.key,
  });

  final String label;
  final TextEditingController controller;
  final String? hint;
  final int minLines;
  final int maxLines;

  /// Longer input is refused; no counter is shown.
  final int? maxLength;
  final bool enabled;
  final TextInputType? keyboardType;
  final TextInputAction? textInputAction;
  final ValueChanged<String>? onChanged;
  final ValueChanged<String>? onSubmitted;

  @override
  Widget build(BuildContext context) => AppCard(
    margin: const EdgeInsets.fromLTRB(
      AppSpacing.page,
      AppSpacing.m,
      AppSpacing.page,
      0,
    ),
    padding: const EdgeInsetsDirectional.fromSTEB(16, 10, 12, 2),
    child: MergeSemantics(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(label, style: context.text.small),
          TextField(
            controller: controller,
            enabled: enabled,
            minLines: minLines,
            maxLines: maxLines,
            keyboardType: keyboardType,
            textInputAction: textInputAction,
            inputFormatters: [
              if (maxLength case final length?)
                LengthLimitingTextInputFormatter(length),
            ],
            style: context.text.input,
            decoration: InputDecoration(
              isDense: true,
              border: InputBorder.none,
              contentPadding: const EdgeInsets.symmetric(vertical: 10),
              hintText: hint,
              hintStyle: context.text.input.copyWith(
                color: context.colors.muted,
              ),
            ),
            onChanged: onChanged,
            onSubmitted: onSubmitted,
          ),
        ],
      ),
    ),
  );
}

/// What is wrong with a form, worded when it is drawn, so that it follows a
/// change of language.
typedef FormError = String Function(BuildContext context);

/// A form's error line, announced by screen readers when it appears. Takes no
/// room while there is none.
class FormErrorText extends StatelessWidget {
  const FormErrorText(this.message, {super.key});

  final String? message;

  @override
  Widget build(BuildContext context) {
    final message = this.message;
    if (message == null) return const SizedBox(height: AppSpacing.l);
    return Semantics(
      liveRegion: true,
      child: Padding(
        padding: const EdgeInsets.symmetric(
          horizontal: AppSpacing.note,
          vertical: AppSpacing.s,
        ),
        child: Text(
          message,
          style: context.text.small.copyWith(color: context.colors.danger),
        ),
      ),
    );
  }
}
