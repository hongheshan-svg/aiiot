import 'dart:async';

import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/errors/error_messages.dart';
import '../../../core/fake/fake_backend.dart';
import '../../../core/fake/fake_seed.dart';
import '../../../core/i18n/core_strings.dart';
import '../../../core/routing/app_paths.dart';
import '../../../core/widgets/busy_button.dart';
import '../../../core/widgets/code_input.dart';
import '../../../core/widgets/content_width.dart';
import '../../../core/widgets/dev_banner.dart';
import '../../../core/widgets/message_view.dart';
import '../../../core/widgets/toy_avatar.dart';
import '../devices_strings.dart';
import 'devices_controller.dart';

/// Binds a toy with the six digits it reads out.
class BindDevicePage extends ConsumerStatefulWidget {
  const BindDevicePage({super.key});

  @override
  ConsumerState<BindDevicePage> createState() => _BindDevicePageState();
}

class _BindDevicePageState extends ConsumerState<BindDevicePage> {
  final _code = TextEditingController();
  final _name = TextEditingController();
  bool _busy = false;
  Object? _error;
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
    if (_error != null && _code.text.length < 6) _error = null;
    setState(() {});
  }

  Future<void> _submit() async {
    if (_busy || _code.text.length != 6) return;
    FocusScope.of(context).unfocus();
    setState(() {
      _busy = true;
      _error = null;
    });
    final name = _name.text.trim();
    try {
      final device = await ref
          .read(devicesControllerProvider.notifier)
          .bind(activationCode: _code.text, name: name.isEmpty ? null : name);
      if (mounted) setState(() => _bound = device);
    } on ApiException catch (error) {
      if (mounted) setState(() => _error = error);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  /// This page can say more than the general messages about these three.
  String _message(BuildContext context, Object error) {
    final strings = DevicesStrings.of(context);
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
    }
    return errorMessage(context, error);
  }

  @override
  Widget build(BuildContext context) {
    // Keeps the list loaded while this page adds to it.
    ref.watch(devicesControllerProvider);
    final strings = DevicesStrings.of(context);
    final bound = _bound;
    return Scaffold(
      appBar: AppBar(title: Text(strings.bindTitle)),
      body: ContentWidth(
        child: bound == null ? _form(context) : _Success(device: bound),
      ),
    );
  }

  Widget _form(BuildContext context) {
    final theme = Theme.of(context);
    final strings = DevicesStrings.of(context);
    final error = _error;
    return ListView(
      padding: const EdgeInsets.fromLTRB(20, 16, 20, 32),
      children: [
        Text(strings.bindHeadline, style: theme.textTheme.headlineSmall),
        const SizedBox(height: 8),
        Text(
          strings.bindHelp,
          style: theme.textTheme.bodyMedium?.copyWith(
            color: theme.colorScheme.onSurfaceVariant,
          ),
        ),
        const SizedBox(height: 24),
        CodeInput(
          controller: _code,
          label: strings.activationCode,
          hasError: error != null,
          enabled: !_busy,
        ),
        if (error != null) ...[
          const SizedBox(height: 12),
          Semantics(
            liveRegion: true,
            child: Text(
              _message(context, error),
              style: theme.textTheme.bodyMedium?.copyWith(
                color: theme.colorScheme.error,
              ),
            ),
          ),
        ],
        const SizedBox(height: 24),
        TextField(
          controller: _name,
          enabled: !_busy,
          textInputAction: TextInputAction.done,
          inputFormatters: [LengthLimitingTextInputFormatter(32)],
          decoration: InputDecoration(
            labelText: strings.nameLabel,
            hintText: strings.nameHint,
          ),
          onSubmitted: (_) => unawaited(_submit()),
        ),
        const SizedBox(height: 24),
        BusyButton(
          label: strings.bindAction,
          busy: _busy,
          onPressed: _code.text.length == 6 ? _submit : null,
        ),
        const SizedBox(height: 12),
        Wrap(
          alignment: WrapAlignment.center,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: [
            Text(strings.notConnected),
            TextButton(
              onPressed: () => context.push(AppPaths.provisioning),
              child: Text(strings.setUpWifi),
            ),
          ],
        ),
        const SizedBox(height: 24),
        DevBanner(
          text: strings.bindDevHint(
            '${FakeSeed.rabbitCode}, ${FakeSeed.whaleCode}',
            FakeBackend.expiredActivationCode,
            FakeBackend.boundActivationCode,
          ),
        ),
      ],
    );
  }
}

class _Success extends StatelessWidget {
  const _Success({required this.device});

  final Device device;

  @override
  Widget build(BuildContext context) {
    final strings = DevicesStrings.of(context);
    return MessageView(
      image: ToyAvatar(seed: device.id, awake: true, size: 144),
      title: strings.boundTitle(device.name),
      message: strings.boundMessage,
      action: FilledButton(
        onPressed: () => context.go(AppPaths.devices),
        child: Text(CoreStrings.of(context).done),
      ),
    );
  }
}
