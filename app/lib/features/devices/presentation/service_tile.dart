// Calling a service of a device: asking for its arguments, asking first where
// that matters, and saying what came of it.

import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/modules/device_strings.dart';
import '../../../core/modules/property_rows.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_icons.dart';
import '../../../core/widgets/cards.dart';
import '../../../core/widgets/overlays.dart';
import '../data/devices_repository_provider.dart';
import 'device_controllers.dart';
import 'service_form.dart';

/// Asks what has to be asked, calls the service and says what came of it.
///
/// A service marked `confirm` is asked about first; [alwaysAsk] also asks before
/// one without arguments, where a tap on a list row alone would call it.
Future<void> runService(
  BuildContext context,
  WidgetRef ref, {
  required DeviceDetail device,
  required ThingService service,
  required DeviceStrings strings,
  required ValueChanged<bool> onRunning,
  Future<void> Function()? onUnusable,
  bool alwaysAsk = false,
}) async {
  final wanted = ServiceArgument.parse(service.inputSchema);
  if (wanted == null) return;
  Map<String, Object?> arguments = const {};
  if (wanted.isNotEmpty) {
    final entered = await showAppSheet<Map<String, Object?>>(
      context,
      title: service.name,
      builder: (_) => ServiceForm(
        arguments: wanted,
        strings: strings,
        labels: {
          for (final property in device.properties)
            property.id: (
              name: property.name,
              choices: {
                for (final option
                    in property.options ?? <ThingPropertyOption>[])
                  option.value: option.name,
              },
            ),
        },
      ),
    );
    if (entered == null) return;
    arguments = entered;
  }
  if (service.confirm || (alwaysAsk && wanted.isEmpty)) {
    if (!context.mounted ||
        !await showConfirmDialog(
          context,
          title: strings.runTitle(service.name),
          message:
              service.description ?? strings.confirmWriteMessage(device.name),
          confirmLabel: strings.run,
        )) {
      return;
    }
  }
  if (!context.mounted) return;
  final repository = ref.read(devicesRepositoryProvider);
  onRunning(true);
  try {
    final result = await repository.invoke(device.id, service.id, arguments);
    if (!context.mounted) return;
    // What the call changed shows on the device's page.
    ref.invalidate(shadowProvider(device.id));
    if (result == false) {
      showMessage(context, strings.serviceRefused);
    } else if (result == null || result == true) {
      showMessage(context, strings.serviceDone);
    } else {
      unawaited(_showResult(context, strings, service.name, result, device));
    }
  } on ApiException catch (error) {
    if (!context.mounted) return;
    if (error.matches(ErrorCode.deviceTimeout) ||
        error.code == ApiException.timeout ||
        error.code == ApiException.network) {
      showMessage(context, strings.serviceUncertain);
    } else {
      showDeviceError(context, strings, error);
      if (error.matches(ErrorCode.deviceOffline) ||
          error.matches(ErrorCode.deviceDisabled)) {
        await onUnusable?.call();
      }
    }
  } finally {
    if (context.mounted) onRunning(false);
  }
}

/// [showError], in the product's words where it has its own.
void showDeviceError(
  BuildContext context,
  DeviceStrings strings,
  ApiException error,
) {
  final own = strings.errorText(error);
  own == null ? showError(context, error) : showMessage(context, own);
}

Future<void> _showResult(
  BuildContext context,
  DeviceStrings strings,
  String title,
  Object result,
  DeviceDetail device,
) => showAppSheet<void>(
  context,
  title: title,
  builder: (context) {
    if (result is! Map) {
      return Padding(
        padding: const EdgeInsets.symmetric(horizontal: AppSpacing.xl),
        child: Text('$result', style: context.text.regular),
      );
    }
    return GroupCard(
      dividerIndent: AppSpacing.ml,
      children: [
        for (final MapEntry(:key, :value) in result.entries)
          if (device.properties
                  .where((property) => property.id == key)
                  .firstOrNull
              case final property?)
            ListRow(
              title: property.name,
              value: formatValue(context, strings, property, value),
            )
          else
            ListRow(title: '$key', value: '$value'),
      ],
    );
  },
);

/// A service on the device page: one tap for a button, a form otherwise.
class ServiceTile extends ConsumerStatefulWidget {
  const ServiceTile({
    required this.device,
    required this.service,
    required this.strings,
    super.key,
  });

  final DeviceDetail device;
  final ThingService service;
  final DeviceStrings strings;

  @override
  ConsumerState<ServiceTile> createState() => _ServiceTileState();
}

class _ServiceTileState extends ConsumerState<ServiceTile> {
  bool _running = false;

  @override
  Widget build(BuildContext context) {
    final (device, service, strings) = (
      widget.device,
      widget.service,
      widget.strings,
    );
    final supported = ServiceArgument.parse(service.inputSchema) != null;
    final usable =
        supported && device.online && device.status == DeviceStatus.active;
    return ListRow(
      key: ValueKey('service.${service.id}'),
      title: service.name,
      subtitle: supported ? service.description : strings.serviceUnsupported,
      icon: service.widget == 'button' ? AppIcons.power : AppIcons.sparkle,
      tone: usable ? IconTone.blue : IconTone.gray,
      titleColor: usable || _running ? null : context.colors.faint,
      trailing: _running
          ? const SizedBox.square(
              dimension: 20,
              child: CircularProgressIndicator(strokeWidth: 2.4),
            )
          : null,
      onTap: usable && !_running
          ? () => unawaited(
              runService(
                context,
                ref,
                device: device,
                service: service,
                strings: strings,
                onRunning: (running) {
                  if (mounted) setState(() => _running = running);
                },
                onUnusable: () => ref
                    .read(deviceProvider(device.id).notifier)
                    .refresh()
                    .onError<ApiException>((_, _) {}),
              ),
            )
          : null,
    );
  }
}
