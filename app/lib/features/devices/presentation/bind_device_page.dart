import 'dart:async';

import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/config/app_config.dart';
import '../../../core/errors/error_messages.dart';
import '../../../core/fake/fake_backend.dart';
import '../../../core/fake/fake_seed.dart';
import '../../../core/i18n/core_strings.dart';
import '../../../core/routing/app_paths.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_icons.dart';
import '../../../core/widgets/app_scaffold.dart';
import '../../../core/widgets/buttons.dart';
import '../../../core/widgets/cards.dart';
import '../../../core/widgets/code_input.dart';
import '../../../core/widgets/dev_banner.dart';
import '../../../core/widgets/inputs.dart';
import '../../../core/widgets/overlays.dart';
import '../devices_strings.dart';
import 'devices_controller.dart';

/// The steps of adding a toy, in order. They replace each other within one
/// page, so that back walks through them.
enum _Step { turnOn, guide, code, done }

/// Adds a toy: turn it on, connect it to Wi-Fi through its hotspot, then bind it
/// with the six digits it reads out.
class BindDevicePage extends ConsumerStatefulWidget {
  const BindDevicePage({this.startAtGuide = false, super.key});

  /// Opens at the Wi-Fi guide.
  final bool startAtGuide;

  @override
  ConsumerState<BindDevicePage> createState() => _BindDevicePageState();
}

class _BindDevicePageState extends ConsumerState<BindDevicePage> {
  final _code = TextEditingController();
  final _name = TextEditingController();
  late _Step _step = widget.startAtGuide ? _Step.guide : _Step.turnOn;

  /// Whether the code step was reached through the guide.
  late bool _sawGuide = widget.startAtGuide;
  bool _busy = false;
  Object? _error;

  /// The code was submitted with too few digits.
  bool _short = false;
  Device? _bound;

  @override
  void initState() {
    super.initState();
    _code.addListener(_onCodeChanged);
  }

  @override
  void dispose() {
    _code.dispose();
    _name.dispose();
    super.dispose();
  }

  void _onCodeChanged() {
    // The old error does not apply to the digits being typed now.
    if (_code.text.length < 6) _error = null;
    _short = false;
    setState(() {});
  }

  /// Something was entered that leaving would throw away.
  bool get _started =>
      _bound == null &&
      (_busy || _code.text.isNotEmpty || _name.text.isNotEmpty);

  void _show(_Step step) {
    FocusScope.of(context).unfocus();
    setState(() {
      if (step == _Step.guide) _sawGuide = true;
      _step = step;
    });
  }

  Future<void> _back() async {
    switch (_step) {
      case _Step.code:
        _show(_sawGuide ? _Step.guide : _Step.turnOn);
      case _Step.guide:
        _show(_Step.turnOn);
      case _Step.done:
        context.go(AppPaths.devices);
      case _Step.turnOn:
        final strings = DevicesStrings.of(context);
        if (_started &&
            !await showConfirmDialog(
              context,
              title: strings.leaveTitle,
              message: strings.leaveMessage,
              confirmLabel: strings.leave,
            )) {
          return;
        }
        if (mounted) context.go(AppPaths.devices);
    }
  }

  Future<void> _submit() async {
    if (_busy) return;
    if (_code.text.length != 6) {
      setState(() => _short = true);
      return;
    }
    FocusScope.of(context).unfocus();
    setState(() {
      _busy = true;
      _error = null;
    });
    final name = _name.text.trim();
    try {
      final controller = ref.read(devicesControllerProvider.notifier);
      final device = await controller.bind(
        activationCode: _code.text,
        name: name.isEmpty ? null : name,
      );
      unawaited(HapticFeedback.lightImpact());
      if (mounted) {
        setState(() {
          _bound = device;
          _step = _Step.done;
        });
      }
    } on ApiException catch (error) {
      if (mounted) setState(() => _error = error);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  /// This page can say more than the general messages about some codes.
  String? _message(BuildContext context) {
    final strings = DevicesStrings.of(context);
    if (_short) return strings.codeShort;
    final error = _error;
    if (error == null) return null;
    if (error is ApiException) {
      if (error.matches(ErrorCode.deviceActivationCodeInvalid)) {
        return strings.codeInvalid;
      }
      if (error.matches(ErrorCode.deviceActivationCodeExpired)) {
        return strings.codeExpired;
      }
      if (error.matches(ErrorCode.deviceAlreadyBound)) {
        return strings.alreadyBound;
      }
      if (error.code == ApiException.timeout) {
        return CoreStrings.of(context).resultUncertain;
      }
    }
    return errorMessage(context, error);
  }

  @override
  Widget build(BuildContext context) {
    // Keeps the list loaded while this page adds to it.
    ref.watch(devicesControllerProvider);
    final strings = DevicesStrings.of(context);
    return PopScope(
      canPop: _step == _Step.turnOn && !_started,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop) unawaited(_back());
      },
      child: AppScaffold(
        halo: AppHalo.violet,
        header: SubPageBar(
          title: _step == _Step.code ? strings.bindTitle : strings.addTitle,
          onBack: () => unawaited(_back()),
        ),
        body: Column(
          children: [
            const SizedBox(height: AppSpacing.xs),
            StepBars(current: _step.index + 1, total: _Step.values.length),
            Expanded(
              child: ListView(
                key: ValueKey(_step),
                keyboardDismissBehavior:
                    ScrollViewKeyboardDismissBehavior.onDrag,
                padding: const EdgeInsets.symmetric(vertical: AppSpacing.xxl),
                children: switch (_step) {
                  _Step.turnOn => _turnOn(context),
                  _Step.guide => _guide(context),
                  _Step.code => _codeEntry(context),
                  _Step.done => _done(context),
                },
              ),
            ),
          ],
        ),
        bottom: Column(
          mainAxisSize: MainAxisSize.min,
          spacing: AppSpacing.xxs,
          children: switch (_step) {
            _Step.turnOn => [
              AppButton(
                key: const Key('bind.next'),
                label: strings.next,
                onPressed: () => _show(_Step.guide),
              ),
              TextLink(
                key: const Key('bind.alreadyOnline'),
                label: strings.alreadyOnline,
                onPressed: () {
                  _sawGuide = false;
                  _show(_Step.code);
                },
              ),
            ],
            _Step.guide => [
              AppButton(
                key: const Key('bind.toCode'),
                label: strings.toCode,
                onPressed: () => _show(_Step.code),
              ),
            ],
            _Step.code => [
              AppButton(
                key: const Key('bind.submit'),
                label: strings.bindAction,
                busy: _busy,
                onPressed: _code.text.length == 6 ? _submit : null,
              ),
            ],
            _Step.done => [
              AppButton(
                key: const Key('bind.done'),
                label: CoreStrings.of(context).done,
                onPressed: () => context.go(AppPaths.device(_bound!.id)),
              ),
            ],
          },
        ),
      ),
    );
  }

  /// The centred heading of a step.
  Widget _heading(BuildContext context, String title, String help) => Padding(
    padding: const EdgeInsets.symmetric(horizontal: AppSpacing.note),
    child: Column(
      children: [
        Semantics(
          header: true,
          child: Text(
            title,
            style: context.text.section,
            textAlign: TextAlign.center,
          ),
        ),
        const SizedBox(height: AppSpacing.xs),
        Text(help, style: context.text.regular, textAlign: TextAlign.center),
      ],
    ),
  );

  List<Widget> _turnOn(BuildContext context) {
    final strings = DevicesStrings.of(context);
    return [
      const Center(
        child: IconCircle(AppIcons.sparkle, tone: IconTone.purple, size: 96),
      ),
      const SizedBox(height: AppSpacing.xl),
      _heading(context, strings.turnOnTitle, strings.turnOnHelp),
      const SizedBox(height: AppSpacing.xxl),
      GroupCard(
        children: [
          ListRow(
            icon: AppIcons.power,
            tone: IconTone.purple,
            title: strings.newToy,
            subtitle: strings.newToyHelp,
          ),
          ListRow(
            icon: AppIcons.volume,
            title: strings.usedToy,
            subtitle: strings.usedToyHelp,
          ),
        ],
      ),
    ];
  }

  List<Widget> _guide(BuildContext context) {
    final strings = DevicesStrings.of(context);
    final config = ref.watch(appConfigProvider);
    return [
      _heading(context, strings.guideTitle, strings.guideHelp),
      const SizedBox(height: AppSpacing.xl),
      AppCard(
        child: NumberedList(
          strings.guideSteps(config.hotspotPrefix, config.portalAddress),
        ),
      ),
      Padding(
        padding: const EdgeInsets.fromLTRB(
          AppSpacing.note,
          AppSpacing.m,
          AppSpacing.note,
          0,
        ),
        child: Text(strings.guideNote, style: context.text.small),
      ),
    ];
  }

  List<Widget> _codeEntry(BuildContext context) {
    final strings = DevicesStrings.of(context);
    final message = _message(context);
    return [
      const Center(
        child: IconCircle(AppIcons.sparkle, tone: IconTone.purple, size: 72),
      ),
      const SizedBox(height: AppSpacing.m),
      Padding(
        padding: const EdgeInsets.symmetric(horizontal: AppSpacing.note),
        child: Text(
          strings.bindHelp,
          style: context.text.small,
          textAlign: TextAlign.center,
        ),
      ),
      const SizedBox(height: AppSpacing.xl),
      Padding(
        padding: const EdgeInsets.symmetric(horizontal: AppSpacing.page),
        child: CodeInput(
          key: const Key('bind.code'),
          controller: _code,
          label: strings.activationCode,
          hasError: message != null,
          enabled: !_busy,
          onSubmitted: (_) => unawaited(_submit()),
        ),
      ),
      LabeledField(
        key: const Key('bind.name'),
        label: strings.nameLabel,
        controller: _name,
        maxLength: 32,
        enabled: !_busy,
        textInputAction: TextInputAction.done,
        onChanged: (_) => setState(() {}),
        onSubmitted: (_) => unawaited(_submit()),
      ),
      FormErrorText(message),
      DevBanner(
        text: strings.bindDevHint(
          '${FakeSeed.rabbitCode}, ${FakeSeed.whaleCode}',
          FakeBackend.expiredActivationCode,
          FakeBackend.boundActivationCode,
        ),
      ),
    ];
  }

  /// Choosing a character belongs here once that page exists; until then this
  /// step confirms and leads to the device.
  List<Widget> _done(BuildContext context) {
    final strings = DevicesStrings.of(context);
    return [
      const Center(
        child: IconCircle(AppIcons.sparkle, tone: IconTone.purple, size: 96),
      ),
      const SizedBox(height: AppSpacing.xl),
      Semantics(
        liveRegion: true,
        child: _heading(
          context,
          strings.boundTitle(_bound!.name),
          strings.boundMessage,
        ),
      ),
    ];
  }
}
