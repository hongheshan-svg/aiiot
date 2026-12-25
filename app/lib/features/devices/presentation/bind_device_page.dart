import 'dart:async';

import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/errors/error_messages.dart';
import '../../../core/fake/fake_backend.dart';
import '../../../core/fake/fake_products.dart';
import '../../../core/i18n/core_strings.dart';
import '../../../core/modules/device_look.dart';
import '../../../core/modules/module_registry.dart';
import '../../../core/modules/product_module.dart';
import '../../../core/routing/app_paths.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_icons.dart';
import '../../../core/widgets/app_scaffold.dart';
import '../../../core/widgets/buttons.dart';
import '../../../core/widgets/cards.dart';
import '../../../core/widgets/code_input.dart';
import '../../../core/widgets/dev_banner.dart';
import '../../../core/widgets/inputs.dart';
import '../../../core/widgets/message_view.dart';
import '../../../core/widgets/overlays.dart';
import '../devices_strings.dart';
import 'code_scanner.dart';
import 'devices_controller.dart';

/// What the server takes as a code: the six digits a device reads out or shows,
/// or the longer claim code printed for it.
bool isBindCode(String text) {
  final code = text.trim();
  if (RegExp(r'^[0-9]{6}$').hasMatch(code)) return true;
  return RegExp(r'^[0-9A-Za-z -]{20,40}$').hasMatch(code) &&
      code.replaceAll(RegExp('[ -]'), '').length == 20;
}

/// Adds a device. One page asks for a code of either kind, in neutral words; a
/// module with its own way to get there leads through its steps in its words.
class BindDevicePage extends ConsumerStatefulWidget {
  const BindDevicePage({this.startAtGuide = false, this.module, super.key});

  /// Opens at the last step of a module's guide, the one before the code.
  final bool startAtGuide;

  /// The module whose guide to start with.
  final String? module;

  @override
  ConsumerState<BindDevicePage> createState() => _BindDevicePageState();
}

class _BindDevicePageState extends ConsumerState<BindDevicePage> {
  final _code = TextEditingController();
  final _name = TextEditingController();

  /// Null on the page asking for a code of any kind.
  BindingGuide? _guide;

  /// The guide was chosen on that page, so back returns there.
  bool _chosen = false;

  /// Where to begin is settled once the devices are known.
  bool _decided = false;

  /// The step of the guide; its length stands for the code.
  int _step = 0;

  /// Whether the code step was reached through the guide's steps.
  bool _sawSteps = false;
  bool _busy = false;
  Object? _error;

  /// The code was submitted unfinished.
  bool _short = false;
  Device? _bound;

  bool get _atCode => _guide == null || _step == _guide!.steps.length;

  @override
  void initState() {
    super.initState();
    _code.addListener(_onCodeChanged);
    final asked = widget.module;
    if (asked != null || widget.startAtGuide) {
      final registry = ref.read(moduleRegistryProvider);
      _guide = asked != null
          ? registry.of(asked).bindingGuide
          : registry.all.map((m) => m.bindingGuide).nonNulls.firstOrNull;
      _decided = true;
      if (_guide case final guide? when widget.startAtGuide) {
        _step = guide.steps.length - 1;
        _sawSteps = true;
      }
    }
  }

  @override
  void dispose() {
    _code.dispose();
    _name.dispose();
    super.dispose();
  }

  /// Someone whose devices are all of one kind that has a guide starts with it.
  void _decide(List<Device>? devices) {
    if (_decided) return;
    _decided = true;
    if (devices == null || devices.isEmpty) return;
    final registry = ref.read(moduleRegistryProvider);
    final modules = {for (final d in devices) registry.of(d.display.module)};
    if (modules.length == 1) _guide = modules.single.bindingGuide;
  }

  void _onCodeChanged() {
    // The old error does not apply to what is being typed now.
    if (_guide == null || _code.text.length < 6) _error = null;
    _short = false;
    setState(() {});
  }

  /// Something was entered that leaving would throw away.
  bool get _started =>
      _bound == null &&
      (_busy || _code.text.isNotEmpty || _name.text.isNotEmpty);

  void _show(int step) {
    FocusScope.of(context).unfocus();
    setState(() {
      if (step == _guide!.steps.length - 1) _sawSteps = true;
      _step = step;
    });
  }

  void _choose(BindingGuide guide) => setState(() {
    _code.clear();
    _error = null;
    _guide = guide;
    _chosen = true;
    _step = 0;
    _sawSteps = false;
  });

  /// Whether going back leaves the page.
  bool get _atStart => _bound == null && (_guide == null || _step == 0);

  Future<void> _back() async {
    final guide = _guide;
    if (_bound != null) return context.go(AppPaths.devices);
    if (guide != null && _step > 0) {
      _show(_step == guide.steps.length && !_sawSteps ? 0 : _step - 1);
      return;
    }
    if (guide != null && _chosen) {
      setState(() {
        _code.clear();
        _error = null;
        _guide = null;
        _chosen = false;
      });
      return;
    }
    final strings = DevicesStrings.of(context);
    if (_started &&
        !await showConfirmDialog(
          context,
          title: strings.leaveTitle,
          message: guide?.words(context).leaveMessage ?? strings.leaveMessage,
          confirmLabel: strings.leave,
        )) {
      return;
    }
    if (mounted) context.go(AppPaths.devices);
  }

  bool get _complete =>
      _guide == null ? isBindCode(_code.text) : _code.text.length == 6;

  Future<void> _submit() async {
    if (_busy) return;
    if (!_complete) {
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
        activationCode: _code.text.trim(),
        name: name.isEmpty ? null : name,
      );
      unawaited(HapticFeedback.lightImpact());
      if (mounted) setState(() => _bound = device);
    } on ApiException catch (error) {
      if (mounted) setState(() => _error = error);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _paste() async {
    final data = await Clipboard.getData(Clipboard.kTextPlain);
    final text = data?.text?.trim() ?? '';
    if (mounted && text.isNotEmpty) _code.text = text;
  }

  Future<void> _scan() async {
    FocusScope.of(context).unfocus();
    final code = await ref.read(codeScannerProvider)(context);
    if (mounted && code != null) _code.text = code.trim();
  }

  /// This page can say more than the general messages about some codes.
  String? _message(BuildContext context) {
    final strings = DevicesStrings.of(context);
    final words = _guide?.words(context);
    if (_short) return words?.codeShort ?? strings.codeShort;
    final error = _error;
    if (error == null) return null;
    if (error is ApiException) {
      if (error.matches(ErrorCode.deviceActivationCodeInvalid)) {
        return words?.codeInvalid ?? strings.codeInvalid;
      }
      if (error.matches(ErrorCode.deviceActivationCodeExpired)) {
        return words?.codeExpired ?? strings.codeExpired;
      }
      if (error.matches(ErrorCode.deviceAlreadyBound)) {
        return words?.alreadyBound ?? strings.alreadyBound;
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
    final devices = ref.watch(devicesControllerProvider);
    final strings = DevicesStrings.of(context);
    if (!_decided && (devices.hasValue || devices.hasError)) {
      _decide(devices.value?.items);
    }
    final guide = _guide;
    final words = guide?.words(context);
    final total = guide == null ? 0 : guide.steps.length + 2;
    final current = _bound != null ? total : _step + 1;
    return PopScope(
      canPop: _atStart && !_started && !_chosen,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop) unawaited(_back());
      },
      child: AppScaffold(
        halo: AppHalo.violet,
        header: SubPageBar(
          title: guide == null
              ? strings.addTitle
              : _atCode && _bound == null
              ? words!.codeTitle
              : words!.addTitle,
          onBack: () => unawaited(_back()),
        ),
        body: !_decided
            ? const LoadingView()
            : Column(
                children: [
                  if (guide != null) ...[
                    const SizedBox(height: AppSpacing.xs),
                    StepBars(current: current, total: total),
                  ],
                  Expanded(
                    child: ListView(
                      key: ValueKey((guide == null, _step, _bound == null)),
                      keyboardDismissBehavior:
                          ScrollViewKeyboardDismissBehavior.onDrag,
                      padding: const EdgeInsets.symmetric(
                        vertical: AppSpacing.xxl,
                      ),
                      children: _bound != null
                          ? _done(context, _bound!)
                          : guide == null
                          ? _anyCode(context)
                          : _atCode
                          ? _guidedCode(context, words!)
                          : guide.steps[_step].body(context, ref),
                    ),
                  ),
                ],
              ),
        bottom: !_decided ? null : _actions(context),
      ),
    );
  }

  Widget _actions(BuildContext context) {
    final strings = DevicesStrings.of(context);
    final guide = _guide;
    return Column(
      mainAxisSize: MainAxisSize.min,
      spacing: AppSpacing.xxs,
      children: [
        if (_bound case final bound?)
          AppButton(
            key: const Key('bind.done'),
            label: CoreStrings.of(context).done,
            onPressed: () => context.go(AppPaths.device(bound.id)),
          )
        else if (_atCode)
          AppButton(
            key: const Key('bind.submit'),
            label: strings.bindAction,
            busy: _busy,
            onPressed: _complete ? _submit : null,
          )
        else ...[
          AppButton(
            key: guide!.steps[_step].actionKey,
            label: guide.steps[_step].actionLabel(context),
            onPressed: () => _show(_step + 1),
          ),
          // For a device that shows its code already.
          if (_step == 0) ...[
            TextLink(
              key: const Key('bind.alreadyOnline'),
              label: guide.skipLabel(context),
              onPressed: () {
                _show(guide.steps.length);
                _sawSteps = false;
              },
            ),
            // Started with this guide because of what the user has: something
            // else is added from the page for any code.
            if (!_chosen)
              TextLink(
                key: const Key('bind.otherDevice'),
                label: strings.otherDevice,
                onPressed: () => setState(() {
                  _code.clear();
                  _error = null;
                  _guide = null;
                }),
              ),
          ],
        ],
      ],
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

  Widget _help(BuildContext context, String text) => Padding(
    padding: const EdgeInsets.symmetric(horizontal: AppSpacing.note),
    child: Text(text, style: context.text.small, textAlign: TextAlign.center),
  );

  Widget _nameField(String label) => LabeledField(
    key: const Key('bind.name'),
    label: label,
    controller: _name,
    maxLength: 32,
    enabled: !_busy,
    textInputAction: TextInputAction.done,
    onChanged: (_) => setState(() {}),
    onSubmitted: (_) => unawaited(_submit()),
  );

  List<Widget> _anyCode(BuildContext context) {
    final strings = DevicesStrings.of(context);
    final registry = ref.watch(moduleRegistryProvider);
    final guides = [
      for (final module in registry.all)
        if (module.bindingGuide case final guide?) (module, guide),
    ];
    final hints = [
      for (final (_, guide) in guides) ?guide.words(context).devHint,
    ];
    return [
      const Center(
        child: IconCircle(AppIcons.scan, tone: IconTone.blue, size: 72),
      ),
      const SizedBox(height: AppSpacing.m),
      _help(context, strings.codeHelp),
      const SizedBox(height: AppSpacing.m),
      LabeledField(
        key: const Key('bind.code'),
        label: strings.codeLabel,
        controller: _code,
        maxLength: 40,
        enabled: !_busy,
        textInputAction: TextInputAction.done,
        onSubmitted: (_) => unawaited(_submit()),
      ),
      Wrap(
        alignment: WrapAlignment.center,
        spacing: AppSpacing.xl,
        children: [
          TextLink(
            key: const Key('bind.paste'),
            label: strings.paste,
            onPressed: _busy ? null : () => unawaited(_paste()),
          ),
          TextLink(
            key: const Key('bind.scan'),
            label: strings.scan,
            onPressed: _busy ? null : () => unawaited(_scan()),
          ),
        ],
      ),
      _nameField(strings.nameLabel),
      FormErrorText(_message(context)),
      if (guides.isNotEmpty) ...[
        SectionHeader(strings.noCodeYet),
        GroupCard(
          children: [
            for (final (module, guide) in guides)
              ListRow(
                key: ValueKey('bind.guide.${module.names.first}'),
                icon: guide.icon,
                tone: module.tone,
                title: guide.title(context),
                subtitle: guide.subtitle(context),
                onTap: () => _choose(guide),
              ),
          ],
        ),
      ],
      DevBanner(
        text: [
          strings.bindDevHint(
            '${FakeProducts.gatewayCode}, ${FakeProducts.boxCode}',
            FakeBackend.expiredActivationCode,
            FakeBackend.boundActivationCode,
          ),
          ...hints,
        ].join('\n'),
      ),
    ];
  }

  List<Widget> _guidedCode(BuildContext context, BindingWords words) {
    final message = _message(context);
    return [
      Center(child: IconCircle(_guide!.icon, tone: IconTone.purple, size: 72)),
      const SizedBox(height: AppSpacing.m),
      _help(context, words.codeHelp),
      const SizedBox(height: AppSpacing.xl),
      Padding(
        padding: const EdgeInsets.symmetric(horizontal: AppSpacing.page),
        child: CodeInput(
          key: const Key('bind.code'),
          controller: _code,
          label: words.codeLabel,
          hasError: message != null,
          enabled: !_busy,
          onSubmitted: (_) => unawaited(_submit()),
        ),
      ),
      _nameField(words.nameLabel),
      FormErrorText(message),
      if (words.devHint case final hint?) DevBanner(text: hint),
    ];
  }

  /// Says what was added, in the words of its product.
  List<Widget> _done(BuildContext context, Device bound) {
    final strings = DevicesStrings.of(context);
    final module = ref.watch(moduleRegistryProvider).of(bound.display.module);
    final words = module.bindingGuide?.words(context);
    final message = words?.boundMessage ?? strings.boundMessage;
    final title = words?.boundTitle ?? strings.boundTitle;
    return [
      Center(
        child: ProductIcon(
          display: bound.display,
          fallback: module.icon,
          tone: module.tone,
          awake: true,
          size: 96,
        ),
      ),
      const SizedBox(height: AppSpacing.xl),
      Semantics(
        liveRegion: true,
        child: _heading(context, title(bound.name), message),
      ),
    ];
  }
}
