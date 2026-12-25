import 'dart:async';

import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/brand/brand_controller.dart';
import '../../../core/errors/error_messages.dart';
import '../../../core/fake/fake_backend.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/buttons.dart';
import '../../../core/widgets/cards.dart';
import '../../../core/widgets/dev_banner.dart';
import '../../../core/widgets/inputs.dart';
import '../../../core/widgets/overlays.dart';
import '../auth_strings.dart';
import '../data/auth_repository_provider.dart';
import '../data/auth_service.dart';
import 'auth_widgets.dart';
import 'calling_codes.dart';

/// Longest wait the send button counts down, whatever the server says.
const _maxWait = 3600;

class SmsLoginForm extends ConsumerStatefulWidget {
  const SmsLoginForm({required this.agreed, required this.footer, super.key});

  final bool agreed;

  /// What the page puts below the button.
  final Widget footer;

  @override
  ConsumerState<SmsLoginForm> createState() => _SmsLoginFormState();
}

class _SmsLoginFormState extends ConsumerState<SmsLoginForm> {
  final _phone = TextEditingController();
  final _code = TextEditingController();
  Timer? _timer;
  int _wait = 0;

  /// Null until the user picks one.
  CallingCode? _chosen;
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
    _wait = seconds.clamp(0, _maxWait);
    _timer = Timer.periodic(const Duration(seconds: 1), (timer) {
      setState(() => _wait--);
      if (_wait <= 0) timer.cancel();
    });
  }

  List<CallingCode> get _offered =>
      offeredCallingCodes(ref.read(brandProvider).phoneCallingCodes);

  /// The chosen code, unless the brand no longer offers it.
  CallingCode get _country {
    final offered = _offered;
    return offered.where((c) => c.code == _chosen?.code).firstOrNull ??
        offered.first;
  }

  String? get _number => normalizePhone(_phone.text, code: _country.code);

  Future<void> _chooseCountry() async {
    final chosen = await showAppSheet<CallingCode>(
      context,
      title: AuthStrings.of(context).callingCode,
      builder: (context) {
        final strings = AuthStrings.of(context);
        return Column(
          children: [
            for (final country in _offered)
              ListRow(
                title: country.region.isEmpty
                    ? country.code
                    : strings.regionName(country.region),
                value: country.code,
                selected: country.code == _country.code,
                onTap: () => Navigator.of(context).pop(country),
              ),
          ],
        );
      },
    );
    if (chosen != null && mounted) setState(() => _chosen = chosen);
  }

  /// The first thing wrong with what a code is asked for.
  String? _phoneProblem(AuthStrings strings) {
    if (!widget.agreed) return strings.agreeRequired;
    if (_number == null) return strings.phoneInvalid;
    return null;
  }

  Future<void> _send() async {
    if (_sending) return;
    final strings = AuthStrings.of(context);
    final problem = _phoneProblem(strings);
    setState(() {
      _error = problem;
      _sending = problem == null;
    });
    if (problem != null) return;
    try {
      final result = await ref
          .read(authRepositoryProvider)
          .sendSmsCode(_number!);
      if (!mounted) return;
      _startWaiting(result.resendAfter);
      showMessage(context, strings.codeSent);
    } on ApiException catch (error) {
      if (!mounted) return;
      _error = errorMessage(context, error);
      if (error.retryAfter case final wait?) _startWaiting(wait.inSeconds);
    } finally {
      if (mounted) setState(() => _sending = false);
    }
  }

  Future<void> _login() async {
    if (_busy) return;
    final strings = AuthStrings.of(context);
    final problem =
        _phoneProblem(strings) ??
        (_code.text.length == 6 ? null : strings.codeInvalid);
    setState(() {
      _error = problem;
      _busy = problem == null;
    });
    if (problem != null) return;
    try {
      await ref
          .read(authServiceProvider)
          .loginWithSms(phone: _number!, code: _code.text);
      TextInput.finishAutofillContext();
    } on ApiException catch (error) {
      if (mounted) _error = errorMessage(context, error);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final strings = AuthStrings.of(context);
    // The field shows the brand's first code.
    ref.watch(brandProvider.select((brand) => brand.phoneCallingCodes));
    return AutofillGroup(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          FormCard(
            children: [
              FormInputRow(
                key: const Key('login.phone'),
                controller: _phone,
                hint: strings.phone,
                prefix: _country.code,
                prefixLabel: strings.callingCode,
                onPrefixTap: () => unawaited(_chooseCountry()),
                keyboardType: TextInputType.phone,
                textInputAction: TextInputAction.next,
                autofillHints: const [AutofillHints.telephoneNumber],
                inputFormatters: const [HalfWidthFormatter()],
              ),
              FormInputRow(
                key: const Key('login.code'),
                controller: _code,
                hint: strings.code,
                keyboardType: TextInputType.number,
                autofillHints: const [AutofillHints.oneTimeCode],
                inputFormatters: [
                  const HalfWidthFormatter(),
                  FilteringTextInputFormatter.digitsOnly,
                  LengthLimitingTextInputFormatter(6),
                ],
                onSubmitted: (_) => unawaited(_login()),
                trailing: TextLink(
                  key: const Key('login.sendCode'),
                  label: _sending
                      ? strings.sending
                      : _wait > 0
                      ? strings.resendIn(_wait)
                      : strings.sendCode,
                  onPressed: _wait > 0 || _sending ? null : _send,
                ),
              ),
            ],
          ),
          FormErrorText(_error),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: AppSpacing.page),
            child: AppButton(
              key: const Key('login.smsSubmit'),
              label: strings.loginByPhone,
              busy: _busy,
              onPressed: _login,
            ),
          ),
          widget.footer,
          DevBanner(
            text: strings.smsDevHint(
              FakeBackend.smsCode,
              FakeBackend.demoPhone.substring(3),
            ),
            actionLabel: strings.fillDemo,
            onAction: () {
              setState(() => _chosen = null);
              _phone.text = FakeBackend.demoPhone.substring(3);
              _code.text = FakeBackend.smsCode;
            },
          ),
        ],
      ),
    );
  }
}
