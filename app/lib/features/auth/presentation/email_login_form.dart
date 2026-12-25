import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/errors/error_messages.dart';
import '../../../core/fake/fake_backend.dart';
import '../../../core/widgets/busy_button.dart';
import '../../../core/widgets/dev_banner.dart';
import '../auth_strings.dart';
import '../data/auth_service.dart';
import 'auth_widgets.dart';

class EmailLoginForm extends ConsumerStatefulWidget {
  const EmailLoginForm({
    required this.agreed,
    required this.agreement,
    super.key,
  });

  final bool agreed;
  final Widget agreement;

  @override
  ConsumerState<EmailLoginForm> createState() => _EmailLoginFormState();
}

class _EmailLoginFormState extends ConsumerState<EmailLoginForm> {
  final _form = GlobalKey<FormState>();
  final _email = TextEditingController();
  final _password = TextEditingController();
  bool _busy = false;
  String? _error;

  @override
  void dispose() {
    _email.dispose();
    _password.dispose();
    super.dispose();
  }

  Future<void> _login() async {
    if (_busy || !_form.currentState!.validate()) return;
    if (!widget.agreed) {
      setState(() => _error = AuthStrings.of(context).agreeRequired);
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await ref
          .read(authServiceProvider)
          .loginWithEmail(email: _email.text.trim(), password: _password.text);
    } on ApiException catch (error) {
      if (mounted) _error = errorMessage(context, error);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final strings = AuthStrings.of(context);
    return Form(
      key: _form,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          TextFormField(
            controller: _email,
            keyboardType: TextInputType.emailAddress,
            autofillHints: const [AutofillHints.email],
            textInputAction: TextInputAction.next,
            decoration: InputDecoration(labelText: strings.email),
            validator: (value) =>
                isEmail(value ?? '') ? null : strings.emailInvalid,
          ),
          const SizedBox(height: 12),
          PasswordField(
            controller: _password,
            validator: (value) =>
                (value ?? '').isEmpty ? strings.passwordRequired : null,
            onSubmitted: () => unawaited(_login()),
          ),
          const SizedBox(height: 8),
          widget.agreement,
          const SizedBox(height: 8),
          FormErrorText(_error),
          BusyButton(label: strings.login, busy: _busy, onPressed: _login),
          const SizedBox(height: 20),
          DevBanner(
            text: strings.emailDevHint(
              FakeBackend.demoEmail,
              FakeBackend.demoPassword,
            ),
            actionLabel: strings.fillDemo,
            onAction: () {
              _email.text = FakeBackend.demoEmail;
              _password.text = FakeBackend.demoPassword;
            },
          ),
        ],
      ),
    );
  }
}
