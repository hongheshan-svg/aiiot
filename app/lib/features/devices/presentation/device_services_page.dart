import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_icons.dart';
import '../../../core/widgets/app_scaffold.dart';
import '../../../core/widgets/cards.dart';
import '../../../core/widgets/message_view.dart';
import '../../../core/widgets/overlays.dart';
import '../data/devices_repository_provider.dart';
import '../devices_strings.dart';
import 'device_controllers.dart';
import 'property_rows.dart';
import 'service_form.dart';

/// What the toy can be asked to do right now.
class DeviceServicesPage extends ConsumerStatefulWidget {
  const DeviceServicesPage(this.deviceId, {super.key});

  final String deviceId;

  @override
  ConsumerState<DeviceServicesPage> createState() => _DeviceServicesPageState();
}

class _DeviceServicesPageState extends ConsumerState<DeviceServicesPage> {
  /// The service waiting for the toy's answer.
  String? _running;

  String get _id => widget.deviceId;

  Future<void> _refresh() async {
    try {
      await Future.wait([
        ref.refresh(servicesProvider(_id).future),
        ref.read(deviceProvider(_id).notifier).refresh(),
      ]);
    } on ApiException catch (error) {
      if (mounted) showError(context, error);
    }
  }

  Future<void> _start(ThingService service, DeviceDetail device) async {
    final strings = DevicesStrings.of(context);
    final wanted = ServiceArgument.parse(service.inputSchema)!;
    Map<String, Object?>? arguments = const {};
    if (wanted.isEmpty) {
      if (!await showConfirmDialog(
        context,
        title: strings.runTitle(service.name),
        message: service.description,
        confirmLabel: strings.run,
      )) {
        return;
      }
    } else {
      arguments = await showAppSheet<Map<String, Object?>>(
        context,
        title: service.name,
        builder: (_) => ServiceForm(
          arguments: wanted,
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
    }
    if (arguments == null || !mounted) return;
    await _invoke(service, device, arguments);
  }

  Future<void> _invoke(
    ThingService service,
    DeviceDetail device,
    Map<String, Object?> arguments,
  ) async {
    final strings = DevicesStrings.of(context);
    final repository = ref.read(devicesRepositoryProvider);
    setState(() => _running = service.id);
    try {
      final result = await repository.invoke(_id, service.id, arguments);
      if (!mounted) return;
      // What the call changed shows on the toy's page.
      ref.invalidate(shadowProvider(_id));
      if (result == false) {
        showMessage(context, strings.serviceRefused);
      } else if (result == null || result == true) {
        showMessage(context, strings.serviceDone);
      } else {
        unawaited(_showResult(service.name, result, device));
      }
    } on ApiException catch (error) {
      if (!mounted) return;
      if (error.matches(ErrorCode.deviceTimeout) ||
          error.code == ApiException.timeout ||
          error.code == ApiException.network) {
        showMessage(context, strings.serviceUncertain);
      } else {
        showError(context, error);
        if (error.matches(ErrorCode.deviceOffline) ||
            error.matches(ErrorCode.deviceDisabled)) {
          await _refresh();
        }
      }
    } finally {
      if (mounted) setState(() => _running = null);
    }
  }

  Future<void> _showResult(String title, Object result, DeviceDetail device) =>
      showAppSheet<void>(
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
                    value: formatValue(context, property, value),
                  )
                else
                  ListRow(title: '$key', value: '$value'),
            ],
          );
        },
      );

  @override
  Widget build(BuildContext context) {
    final strings = DevicesStrings.of(context);
    final device = ref.watch(deviceProvider(_id));
    final services = ref.watch(servicesProvider(_id));
    final error = device.error ?? services.error;
    return AppScaffold(
      header: SubPageBar(title: strings.servicesTitle),
      body: error != null && !device.isLoading && !services.isLoading
          ? ErrorView(
              message:
                  error is ApiException &&
                      error.matches(ErrorCode.deviceNotFound)
                  ? strings.detailNotFound
                  : null,
              onRetry: () {
                ref.invalidate(deviceProvider(_id));
                ref.invalidate(servicesProvider(_id));
              },
            )
          : device.hasValue && services.hasValue
          ? _content(device.requireValue, services.requireValue)
          : const LoadingView(),
    );
  }

  Widget _content(DeviceDetail device, List<ThingService> services) {
    final strings = DevicesStrings.of(context);
    final disabled = device.status == DeviceStatus.disabled;
    final usable = device.online && !disabled && _running == null;
    final running = services
        .where((service) => service.id == _running)
        .firstOrNull;
    return AppRefresh(
      onRefresh: _refresh,
      child: ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        padding: const EdgeInsets.only(
          top: AppSpacing.m,
          bottom: AppSpacing.xxl,
        ),
        children: [
          if (services.isEmpty)
            MessageView(icon: AppIcons.grid, message: strings.noServices)
          else ...[
            if (disabled || !device.online)
              Padding(
                padding: const EdgeInsets.fromLTRB(
                  AppSpacing.note,
                  0,
                  AppSpacing.note,
                  AppSpacing.m,
                ),
                child: Text(
                  disabled ? strings.disabledNote : strings.servicesOffline,
                  style: context.text.small.copyWith(
                    color: context.colors.warning,
                  ),
                ),
              ),
            GroupCard(
              children: [
                for (final service in services) _row(service, device, usable),
              ],
            ),
            if (running != null)
              Padding(
                padding: const EdgeInsets.all(AppSpacing.note),
                child: Semantics(
                  liveRegion: true,
                  child: Text(
                    strings.serviceRunning(running.name),
                    style: context.text.small,
                    textAlign: TextAlign.center,
                  ),
                ),
              ),
          ],
        ],
      ),
    );
  }

  Widget _row(ThingService service, DeviceDetail device, bool usable) {
    final supported = ServiceArgument.parse(service.inputSchema) != null;
    final running = service.id == _running;
    final enabled = usable && supported;
    return ListRow(
      key: ValueKey('service.${service.id}'),
      title: service.name,
      subtitle: supported
          ? service.description
          : DevicesStrings.of(context).serviceUnsupported,
      icon: AppIcons.sparkle,
      tone: supported && device.online ? IconTone.blue : IconTone.gray,
      titleColor: enabled || running ? null : context.colors.faint,
      trailing: running
          ? const SizedBox.square(
              dimension: 20,
              child: CircularProgressIndicator(strokeWidth: 2.4),
            )
          : null,
      onTap: enabled ? () => unawaited(_start(service, device)) : null,
    );
  }
}
