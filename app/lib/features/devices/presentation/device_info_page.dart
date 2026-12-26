import 'dart:async';

import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/i18n/core_strings.dart';
import '../../../core/i18n/formats.dart';
import '../../../core/modules/device_strings.dart';
import '../../../core/modules/module_registry.dart';
import '../../../core/routing/app_paths.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_scaffold.dart';
import '../../../core/widgets/buttons.dart';
import '../../../core/widgets/cards.dart';
import '../../../core/widgets/inputs.dart';
import '../../../core/widgets/message_view.dart';
import '../../../core/widgets/overlays.dart';
import '../data/devices_repository_provider.dart';
import 'device_controllers.dart';
import 'device_words.dart';
import 'devices_controller.dart';

/// Renaming, the identity of the device, and removing it.
class DeviceInfoPage extends ConsumerStatefulWidget {
  const DeviceInfoPage(this.deviceId, {super.key});

  final String deviceId;

  @override
  ConsumerState<DeviceInfoPage> createState() => _DeviceInfoPageState();
}

class _DeviceInfoPageState extends ConsumerState<DeviceInfoPage> {
  final _name = TextEditingController();

  /// The name the field was filled with.
  String? _loaded;
  bool _saving = false;
  bool _removing = false;

  String get _id => widget.deviceId;

  @override
  void dispose() {
    _name.dispose();
    super.dispose();
  }

  bool _unsure(ApiException error) =>
      error.code == ApiException.timeout || error.code == ApiException.network;

  Future<void> _save(DeviceStrings strings) async {
    final name = _name.text.trim();
    if (_saving || name.isEmpty || name == _loaded) return;
    final uncertain = CoreStrings.of(context).resultUncertain;
    final controller = ref.read(deviceProvider(_id).notifier);
    FocusScope.of(context).unfocus();
    setState(() => _saving = true);
    try {
      await controller.rename(name);
      if (mounted) showMessage(context, strings.saved);
    } on ApiException catch (error) {
      if (!mounted) return;
      if (!_unsure(error)) {
        showError(context, error);
      } else {
        showMessage(context, uncertain);
        try {
          await controller.refresh();
        } on ApiException {
          // Still unreachable; the message already says to check.
        }
      }
    } finally {
      if (mounted) setState(() => _saving = false);
    }
  }

  Future<void> _unbind(
    DeviceDetail device,
    DeviceStrings strings,
    List<String> notes,
  ) async {
    final uncertain = CoreStrings.of(context).resultUncertain;
    final confirmed = await showConfirmDialog(
      context,
      title: strings.unbind,
      message: [
        device.bindingRole == BindingRole.owner
            ? strings.unbindOwner(device.name)
            : strings.unbindMember(device.name),
        ...notes,
      ].join('\n'),
      confirmLabel: strings.unbindConfirm,
      destructive: true,
    );
    if (!confirmed || !mounted) return;
    final overlay = Overlay.of(context, rootOverlay: true);
    final repository = ref.read(devicesRepositoryProvider);
    setState(() => _removing = true);
    try {
      await repository.unbind(_id);
    } on ApiException catch (error) {
      // Already gone is what was asked for.
      if (!error.matches(ErrorCode.deviceNotFound)) {
        if (!mounted) return;
        _unsure(error)
            ? showMessage(context, uncertain)
            : showError(context, error);
        setState(() => _removing = false);
        return;
      }
    }
    if (!mounted) return;
    showMessageOn(overlay, strings.unbound);
    ref.invalidate(devicesControllerProvider);
    context.go(AppPaths.devices);
  }

  @override
  Widget build(BuildContext context) {
    final device = ref.watch(deviceProvider(_id));
    final strings = deviceStrings(context, ref, device.value);
    return AppScaffold(
      header: SubPageBar(title: strings.deviceInfo),
      body: switch (device) {
        AsyncValue(:final error?, isLoading: false) => ErrorView(
          message:
              error is ApiException && error.matches(ErrorCode.deviceNotFound)
              ? strings.detailNotFound
              : null,
          onRetry: () => ref.invalidate(deviceProvider(_id)),
        ),
        AsyncValue(:final value?) => _content(value, strings),
        _ => const LoadingView(),
      },
    );
  }

  Widget _content(DeviceDetail device, DeviceStrings strings) {
    final formats = AppFormats.of(context);
    final owner = device.bindingRole == BindingRole.owner;
    if (_loaded != device.name) {
      _loaded = device.name;
      _name.text = device.name;
    }
    final serial = device.serialNumber;
    final module = ref.watch(moduleRegistryProvider).of(device.display.module);
    var notes = const <String>[];
    try {
      notes = module.unbindNotes(context, ref, device);
    } catch (error, stack) {
      // One that fails adds nothing.
      FlutterError.reportError(
        FlutterErrorDetails(exception: error, stack: stack),
      );
    }
    final facts = <(String, String?)>[
      (strings.model, device.product.name),
      (strings.hardwareAddress, device.deviceKey),
      if (device.address case final address?)
        (strings.childDevices, strings.address(address)),
      (strings.firmwareRow, device.firmwareVersion),
      (
        strings.activatedAt,
        device.activatedAt == null ? null : formats.date(device.activatedAt!),
      ),
      (
        strings.lastSeenAt,
        device.lastSeenAt == null ? null : formats.dateTime(device.lastSeenAt!),
      ),
    ];
    return ListView(
      padding: const EdgeInsets.only(bottom: AppSpacing.xxl),
      children: [
        if (owner) ...[
          LabeledField(
            key: const Key('info.name'),
            label: strings.nameField,
            controller: _name,
            maxLength: 32,
            enabled: !_saving && !_removing,
            textInputAction: TextInputAction.done,
            onSubmitted: (_) => unawaited(_save(strings)),
          ),
          Padding(
            padding: const EdgeInsets.fromLTRB(
              AppSpacing.page,
              AppSpacing.l,
              AppSpacing.page,
              0,
            ),
            child: ListenableBuilder(
              listenable: _name,
              builder: (context, _) {
                final name = _name.text.trim();
                return AppButton(
                  key: const Key('info.save'),
                  label: CoreStrings.of(context).save,
                  busy: _saving,
                  onPressed: name.isEmpty || name == _loaded || _removing
                      ? null
                      : () => unawaited(_save(strings)),
                );
              },
            ),
          ),
        ] else ...[
          GroupCard(
            dividerIndent: AppSpacing.ml,
            children: [ListRow(title: strings.nameField, value: device.name)],
          ),
          Padding(
            padding: const EdgeInsets.all(AppSpacing.note),
            child: Text(strings.ownerOnly, style: context.text.small),
          ),
        ],
        const SizedBox(height: AppSpacing.l),
        GroupCard(
          dividerIndent: AppSpacing.ml,
          children: [
            if (serial != null && serial.isNotEmpty)
              ListRow(
                title: strings.serialNumber,
                subtitle: strings.copyHint,
                value: serial,
                onLongPress: () {
                  unawaited(Clipboard.setData(ClipboardData(text: serial)));
                  showMessage(context, strings.copied);
                },
              ),
            for (final (title, value) in facts)
              if (value != null && value.isNotEmpty)
                ListRow(title: title, value: value),
          ],
        ),
        const SizedBox(height: AppSpacing.xxl),
        // A device behind a gateway has no binding of its own to remove.
        if (device.parentId != null)
          Padding(
            padding: const EdgeInsets.all(AppSpacing.note),
            child: Text(
              strings.behindGateway,
              style: context.text.small,
              textAlign: TextAlign.center,
            ),
          )
        else
          AppButton(
            key: const Key('info.unbind'),
            label: strings.unbind,
            kind: AppButtonKind.dangerText,
            busy: _removing,
            onPressed: _saving
                ? null
                : () => unawaited(_unbind(device, strings, notes)),
          ),
      ],
    );
  }
}
