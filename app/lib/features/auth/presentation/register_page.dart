import 'dart:async';

import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/errors/error_messages.dart';
import '../../../core/i18n/core_strings.dart';
import '../../../core/routing/app_paths.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_scaffold.dart';
import '../../../core/widgets/buttons.dart';
import '../../../core/widgets/inputs.dart';
import '../../../core/widgets/legal_links.dart';
import '../../../core/widgets/overlays.dart';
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
  final _email = TextEditingController();
  final _nickname = TextEditingController();
  final _password = TextEditingController();
  final _again = TextEditingController();
  bool _agreed = false;
  bool _busy = false;
  FormError? _error;

  @override
  void dispose() {
    _email.dispose();
    _nickname.dispose();
    _password.dispose();
    _again.dispose();
    super.dispose();
  }

  /// The first thing wrong. The limits are those of the API contract.
  FormError? _problem() {
    if (!_agreed) {
      return (c) => AuthStrings.of(c).agreeRequired;
    }
    if (!isEmail(_email.text)) {
      return (c) => AuthStrings.of(c).emailInvalid;
    }
    if (_nickname.text.trim().isEmpty) {
      return (c) => AuthStrings.of(c).nicknameRequired;
    }
    final length = _password.text.runes.length;
    if (length < 8 || length > 64) {
      return (c) => AuthStrings.of(c).passwordLength;
    }
    if (_again.text != _password.text) {
      return (c) => AuthStrings.of(c).passwordMismatch;
    }
    return null;
  }

  Future<void> _register() async {
    if (_busy) return;
    final strings = AuthStrings.of(context);
    final problem = _problem();
    setState(() {
      _error = problem;
      _busy = problem == null;
    });
    if (problem != null) return;
    // Signing in leaves this page before the message is shown.
    final overlay = Overlay.of(context, rootOverlay: true);
    try {
      await ref
          .read(authServiceProvider)
          .registerWithEmail(
            email: _email.text.trim(),
            password: _password.text,
            nickname: _nickname.text.trim(),
          );
      TextInput.finishAutofillContext();
      showMessageOn(overlay, strings.registered);
    } on ApiException catch (error) {
      if (mounted) {
        _error = (c) => error.code == ApiException.timeout
            ? CoreStrings.of(c).resultUncertain
            : errorMessage(c, error);
      }
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final strings = AuthStrings.of(context);
    return AppScaffold(
      header: SubPageBar(title: strings.registerTitle),
      body: ListView(
        keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
        padding: const EdgeInsets.only(top: AppSpacing.m, bottom: 32),
        children: [
          AutofillGroup(
            child: FormCard(
              children: [
                FormInputRow(
                  key: const Key('register.email'),
                  controller: _email,
                  hint: strings.email,
                  keyboardType: TextInputType.emailAddress,
                  textInputAction: TextInputAction.next,
                  autofillHints: const [AutofillHints.email],
                  inputFormatters: emailFormatters,
                ),
                FormInputRow(
                  key: const Key('register.nickname'),
                  controller: _nickname,
                  hint: strings.nickname,
                  textInputAction: TextInputAction.next,
                  autofillHints: const [AutofillHints.nickname],
                  inputFormatters: [LengthLimitingTextInputFormatter(32)],
                ),
                PasswordInputRow(
                  key: const Key('register.password'),
                  controller: _password,
                  hint: strings.password,
                  isNew: true,
                  textInputAction: TextInputAction.next,
                ),
                PasswordInputRow(
                  key: const Key('register.confirm'),
                  controller: _again,
                  hint: strings.confirmPassword,
                  isNew: true,
                  onSubmitted: (_) => unawaited(_register()),
                ),
              ],
            ),
          ),
          FormErrorText(_error?.call(context)),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: AppSpacing.page),
            child: AppButton(
              key: const Key('register.submit'),
              label: strings.register,
              busy: _busy,
              onPressed: _register,
            ),
          ),
          const SizedBox(height: AppSpacing.m),
          AgreementRow(
            agreed: _agreed,
            onChanged: (value) => setState(() => _agreed = value),
          ),
          Center(
            child: TextLink(
              label: strings.goLogin,
              onPressed: () => context.go(AppPaths.login),
            ),
          ),
        ],
      ),
    );
  }
}
