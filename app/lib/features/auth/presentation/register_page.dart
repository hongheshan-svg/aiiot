import 'dart:async';

import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/errors/error_messages.dart';
import '../../../core/widgets/busy_button.dart';
import '../../../core/widgets/content_width.dart';
import '../auth_strings.dart';
import '../data/auth_service.dart';
import 'auth_widgets.dart';

/// Creates an account with email and password and signs in.
class RegisterPage extends ConsumerStatefulWidget {
  const RegisterPage({super.key});

  @override
  ConsumerState<RegisterPage> createState() => _RegisterPageState();
}

class _RegisterPageState extends ConsumerState<RegisterPage> {
  final _form = GlobalKey<FormState>();
  final _nickname = TextEditingController();
  final _email = TextEditingController();
  final _password = TextEditingController();
  bool _agreed = false;
  bool _busy = false;
  String? _error;

  @override
  void dispose() {
    _nickname.dispose();
    _email.dispose();
    _password.dispose();
    super.dispose();
  }

  Future<void> _register() async {
    if (_busy || !_form.currentState!.validate()) return;
    if (!_agreed) {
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
          .registerWithEmail(
            email: _email.text.trim(),
            password: _password.text,
            nickname: _nickname.text.trim(),
          );
    } on ApiException catch (error) {
      if (mounted) _error = errorMessage(context, error);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final strings = AuthStrings.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(strings.registerTitle)),
      body: ContentWidth(
        maxWidth: 440,
        child: Form(
          key: _form,
          child: ListView(
            padding: const EdgeInsets.fromLTRB(24, 16, 24, 32),
            children: [
              TextFormField(
                controller: _nickname,
                textInputAction: TextInputAction.next,
                inputFormatters: [LengthLimitingTextInputFormatter(32)],
                decoration: InputDecoration(labelText: strings.nickname),
                validator: (value) => (value ?? '').trim().isEmpty
                    ? strings.nicknameRequired
                    : null,
              ),
              const SizedBox(height: 12),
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
                isNew: true,
                helper: strings.passwordHelp,
                validator: (value) =>
                    (value ?? '').length < 8 ? strings.passwordTooShort : null,
                onSubmitted: () => unawaited(_register()),
              ),
              const SizedBox(height: 8),
              AgreementRow(
                agreed: _agreed,
                onChanged: (value) => setState(() => _agreed = value),
              ),
              const SizedBox(height: 8),
              FormErrorText(_error),
              BusyButton(
                label: strings.register,
                busy: _busy,
                onPressed: _register,
              ),
            ],
          ),
        ),
      ),
    );
  }
}
