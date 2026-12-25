import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/modules/device_strings.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_icons.dart';
import '../../../core/widgets/app_scaffold.dart';
import '../../../core/widgets/cards.dart';
import '../../../core/widgets/message_view.dart';
import 'device_controllers.dart';
import 'device_words.dart';
import 'service_form.dart';
import 'service_tile.dart';

/// What the device can be asked to do right now.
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

  Future<void> _start(
    ThingService service,
    DeviceDetail device,
    DeviceStrings strings,
  ) => runService(
    context,
    ref,
    device: device,
    service: service,
    strings: strings,
    alwaysAsk: true,
    onRunning: (running) {
      if (mounted) setState(() => _running = running ? service.id : null);
    },
    onUnusable: _refresh,
  );

  @override
  Widget build(BuildContext context) {
    final device = ref.watch(deviceProvider(_id));
    final services = ref.watch(servicesProvider(_id));
    final strings = deviceStrings(context, ref, device.value);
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
          ? _content(device.requireValue, services.requireValue, strings)
          : const LoadingView(),
    );
  }

  Widget _content(
    DeviceDetail device,
    List<ThingService> services,
    DeviceStrings strings,
  ) {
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
            // Those nobody named are kept apart.
            for (final (advanced, group) in [
              (false, services.where((s) => s.named).toList()),
              (true, services.where((s) => !s.named).toList()),
            ])
              if (group.isNotEmpty) ...[
                if (advanced) ...[
                  SectionHeader(strings.advanced),
                  Padding(
                    padding: const EdgeInsets.fromLTRB(
                      AppSpacing.note,
                      0,
                      AppSpacing.note,
                      AppSpacing.m,
                    ),
                    child: Text(
                      strings.advancedNote,
                      style: context.text.small,
                    ),
                  ),
                ],
                GroupCard(
                  children: [
                    for (final service in group)
                      _row(service, device, usable, strings),
                  ],
                ),
              ],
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

  Widget _row(
    ThingService service,
    DeviceDetail device,
    bool usable,
    DeviceStrings strings,
  ) {
    final supported = ServiceArgument.parse(service.inputSchema) != null;
    final running = service.id == _running;
    final enabled = usable && supported;
    return ListRow(
      key: ValueKey('service.${service.id}'),
      title: service.name,
      subtitle: supported ? service.description : strings.serviceUnsupported,
      icon: AppIcons.sparkle,
      tone: supported && device.online ? IconTone.blue : IconTone.gray,
      titleColor: enabled || running ? null : context.colors.faint,
      trailing: running
          ? const SizedBox.square(
              dimension: 20,
              child: CircularProgressIndicator(strokeWidth: 2.4),
            )
          : null,
      onTap: enabled ? () => unawaited(_start(service, device, strings)) : null,
    );
  }
}
