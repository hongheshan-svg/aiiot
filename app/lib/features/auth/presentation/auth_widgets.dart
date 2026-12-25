import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/brand/brand_controller.dart';
import '../../../core/widgets/external_link.dart';
import '../auth_strings.dart';

final _emailPattern = RegExp(r'^[^@\s]+@[^@\s]+\.[^@\s]+$');

bool isEmail(String text) => _emailPattern.hasMatch(text.trim());

/// Turns what people type into E.164: eleven digits are a Chinese mobile
/// number, anything else needs its country code. Null when it is neither.
String? normalizePhone(String text) {
  final compact = text.replaceAll(RegExp(r'[\s-]'), '');
  if (RegExp(r'^1[3-9]\d{9}$').hasMatch(compact)) return '+86$compact';
  if (RegExp(r'^\+[1-9]\d{6,14}$').hasMatch(compact)) return compact;
  return null;
}

/// A form's error, announced by screen readers when it appears.
class FormErrorText extends StatelessWidget {
  const FormErrorText(this.message, {super.key});

  final String? message;

  @override
  Widget build(BuildContext context) {
    final message = this.message;
    if (message == null) return const SizedBox.shrink();
    final colors = Theme.of(context).colorScheme;
    return Semantics(
      liveRegion: true,
      child: Padding(
        padding: const EdgeInsets.only(bottom: 16),
        child: Text(message, style: TextStyle(color: colors.error)),
      ),
    );
  }
}

/// A password box with a button to reveal the text.
class PasswordField extends StatefulWidget {
  const PasswordField({
    required this.controller,
    required this.validator,
    this.helper,
    this.isNew = false,
    this.onSubmitted,
    super.key,
  });

  final TextEditingController controller;
  final FormFieldValidator<String> validator;
  final String? helper;
  final bool isNew;
  final VoidCallback? onSubmitted;

  @override
  State<PasswordField> createState() => _PasswordFieldState();
}

class _PasswordFieldState extends State<PasswordField> {
  bool _hidden = true;

  @override
  Widget build(BuildContext context) {
    final strings = AuthStrings.of(context);
    return TextFormField(
      controller: widget.controller,
      validator: widget.validator,
      obscureText: _hidden,
      autofillHints: [
        if (widget.isNew) AutofillHints.newPassword else AutofillHints.password,
      ],
      onFieldSubmitted: (_) => widget.onSubmitted?.call(),
      decoration: InputDecoration(
        labelText: strings.password,
        helperText: widget.helper,
        suffixIcon: IconButton(
          tooltip: _hidden ? strings.showPassword : strings.hidePassword,
          icon: Icon(
            _hidden ? Icons.visibility_outlined : Icons.visibility_off_outlined,
          ),
          onPressed: () => setState(() => _hidden = !_hidden),
        ),
      ),
    );
  }
}

/// Consent to the brand's terms. Starts unchecked: consent must be given
/// actively.
class AgreementRow extends ConsumerWidget {
  const AgreementRow({
    required this.agreed,
    required this.onChanged,
    super.key,
  });

  final bool agreed;
  final ValueChanged<bool> onChanged;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final strings = AuthStrings.of(context);
    final brand = ref.watch(brandProvider);
    final style = Theme.of(context).textTheme.bodySmall;
    Widget link(String label, String? url) => TextButton(
      style: TextButton.styleFrom(
        padding: const EdgeInsets.symmetric(horizontal: 4),
        minimumSize: const Size(0, 40),
        textStyle: style?.copyWith(fontWeight: FontWeight.w600),
      ),
      onPressed: () => unawaited(openWebPage(url)),
      child: Text(label),
    );
    return Row(
      children: [
        Checkbox(
          value: agreed,
          semanticLabel:
              '${strings.agreePrefix} ${strings.terms} ${strings.and} '
              '${strings.privacy}',
          onChanged: (value) => onChanged(value ?? false),
        ),
        Expanded(
          child: Wrap(
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              GestureDetector(
                onTap: () => onChanged(!agreed),
                child: Text(strings.agreePrefix, style: style),
              ),
              link(strings.terms, brand.termsUrl),
              Text(strings.and, style: style),
              link(strings.privacy, brand.privacyUrl),
            ],
          ),
        ),
      ],
    );
  }
}
