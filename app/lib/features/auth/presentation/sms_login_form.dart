import 'dart:async';

import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/errors/error_messages.dart';
import '../../../core/fake/fake_backend.dart';
import '../../../core/widgets/busy_button.dart';
import '../../../core/widgets/dev_banner.dart';
import '../../../core/widgets/message_view.dart';
import '../auth_strings.dart';
import '../data/auth_repository_provider.dart';
import '../data/auth_service.dart';
import 'auth_widgets.dart';

class SmsLoginForm extends ConsumerStatefulWidget {
  const SmsLoginForm({
    required this.agreed,
    required this.agreement,
    super.key,
  });

  final bool agreed;
  final Widget agreement;

  @override
  ConsumerState<SmsLoginForm> createState() => _SmsLoginFormState();
}

class _SmsLoginFormState extends ConsumerState<SmsLoginForm> {
  final _phoneField = GlobalKey<FormFieldState<String>>();
  final _form = GlobalKey<FormState>();
  final _phone = TextEditingController();
  final _code = TextEditingController();
  Timer? _timer;
  int _wait = 0;
  bool _sending = false;
  bool _busy = false;
  String? _error;

  @override
  void dispose() {
    _timer?.cancel();
    _phone.dispose();
    _code.dispose();
    super.dispose();
  }

  void _startWaiting(int seconds) {
    _timer?.cancel();
    _wait = seconds;
    _timer = Timer.periodic(const Duration(seconds: 1), (timer) {
      setState(() => _wait--);
      if (_wait <= 0) timer.cancel();
    });
  }

  Future<void> _send() async {
    if (_sending || !(_phoneField.currentState?.validate() ?? false)) return;
    final phone = normalizePhone(_phone.text)!;
    setState(() {
      _sending = true;
      _error = null;
    });
    try {
      final result = await ref.read(authRepositoryProvider).sendSmsCode(phone);
      if (!mounted) return;
      _startWaiting(result.resendAfter);
      showMessage(context, AuthStrings.of(context).codeSent(phone));
    } on ApiException catch (error) {
      if (!mounted) return;
      _error = errorMessage(context, error);
      if (error.retryAfter case final wait?) _startWaiting(wait.inSeconds);
    } finally {
      if (mounted) setState(() => _sending = false);
    }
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
          .loginWithSms(phone: normalizePhone(_phone.text)!, code: _code.text);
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
            key: _phoneField,
            controller: _phone,
            keyboardType: TextInputType.phone,
            autofillHints: const [AutofillHints.telephoneNumber],
            textInputAction: TextInputAction.next,
            decoration: InputDecoration(labelText: strings.phone),
            validator: (value) => normalizePhone(value ?? '') == null
                ? strings.phoneInvalid
                : null,
          ),
          const SizedBox(height: 12),
          TextFormField(
            controller: _code,
            keyboardType: TextInputType.number,
            autofillHints: const [AutofillHints.oneTimeCode],
            inputFormatters: [
              FilteringTextInputFormatter.digitsOnly,
              LengthLimitingTextInputFormatter(6),
            ],
            decoration: InputDecoration(
              labelText: strings.code,
              suffixIcon: Padding(
                padding: const EdgeInsets.only(right: 8),
                child: TextButton(
                  onPressed: _wait > 0 || _sending ? null : _send,
                  child: Text(
                    _wait > 0 ? strings.resendIn(_wait) : strings.sendCode,
                  ),
                ),
              ),
            ),
            validator: (value) =>
                (value ?? '').length == 6 ? null : strings.codeInvalid,
            onFieldSubmitted: (_) => unawaited(_login()),
          ),
          const SizedBox(height: 8),
          widget.agreement,
          const SizedBox(height: 8),
          FormErrorText(_error),
          BusyButton(label: strings.login, busy: _busy, onPressed: _login),
          const SizedBox(height: 20),
          DevBanner(
            text: strings.smsDevHint(
              FakeBackend.smsCode,
              FakeBackend.demoPhone.substring(3),
            ),
            actionLabel: strings.fillDemo,
            onAction: () {
              _phone.text = FakeBackend.demoPhone.substring(3);
              _code.text = FakeBackend.smsCode;
            },
          ),
        ],
      ),
    );
  }
}
