import 'dart:async';

import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/errors/error_messages.dart';
import '../../../core/fake/fake_backend.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_icons.dart';
import '../../../core/widgets/buttons.dart';
import '../../../core/widgets/dev_banner.dart';
import '../../../core/widgets/inputs.dart';
import '../auth_strings.dart';
import '../data/auth_service.dart';
import 'auth_widgets.dart';

class EmailLoginForm extends ConsumerStatefulWidget {
  const EmailLoginForm({required this.agreed, required this.footer, super.key});

  final bool agreed;

  /// What the page puts below the button.
  final Widget footer;

  @override
  ConsumerState<EmailLoginForm> createState() => _EmailLoginFormState();
}

class _EmailLoginFormState extends ConsumerState<EmailLoginForm> {
  final _email = TextEditingController();
  final _password = TextEditingController();
  bool _busy = false;
  FormError? _error;

  @override
  void dispose() {
    _email.dispose();
    _password.dispose();
    super.dispose();
  }

  /// The first thing wrong, in the order the specification lists them.
  FormError? _problem() {
    if (!widget.agreed) {
      return (c) => AuthStrings.of(c).agreeRequired;
    }
    if (!isEmail(_email.text)) {
      return (c) => AuthStrings.of(c).emailInvalid;
    }
    if (_password.text.isEmpty) {
      return (c) => AuthStrings.of(c).passwordRequired;
    }
    return null;
  }

  Future<void> _login() async {
    if (_busy) return;
    final problem = _problem();
    setState(() {
      _error = problem;
      _busy = problem == null;
    });
    if (problem != null) return;
    try {
      await ref
          .read(authServiceProvider)
          .loginWithEmail(email: _email.text.trim(), password: _password.text);
      TextInput.finishAutofillContext();
    } on ApiException catch (error) {
      if (mounted) _error = (c) => errorMessage(c, error);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final strings = AuthStrings.of(context);
    return AutofillGroup(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          FormCard(
            children: [
              FormInputRow(
                key: const Key('login.email'),
                controller: _email,
                hint: strings.email,
                icon: AppIcons.user,
                keyboardType: TextInputType.emailAddress,
                textInputAction: TextInputAction.next,
                autofillHints: const [AutofillHints.email],
                inputFormatters: emailFormatters,
              ),
              PasswordInputRow(
                key: const Key('login.password'),
                controller: _password,
                hint: strings.password,
                icon: AppIcons.shield,
                onSubmitted: (_) => unawaited(_login()),
              ),
            ],
          ),
          FormErrorText(_error?.call(context)),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: AppSpacing.page),
            child: AppButton(
              key: const Key('login.submit'),
              label: strings.login,
              busy: _busy,
              onPressed: _login,
            ),
          ),
          widget.footer,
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
