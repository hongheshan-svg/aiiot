import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';

import '../../../core/routing/app_paths.dart';
import '../../../core/widgets/placeholder_page.dart';
import '../devices_strings.dart';

/// Placeholder. Will hold properties, rename, change of agent and unbind.
class DeviceDetailPage extends StatelessWidget {
  const DeviceDetailPage(this.deviceId, {super.key});

  final String deviceId;

  @override
  Widget build(BuildContext context) {
    final strings = DevicesStrings.of(context);
    return PlaceholderPage(
      title: strings.detailTitle,
      message: strings.detailPlaceholder,
      links: [
        (
          label: strings.conversations,
          onTap: () => context.go(AppPaths.deviceSessions(deviceId)),
        ),
        (
          label: strings.servicesTitle,
          onTap: () => context.go(AppPaths.deviceServices(deviceId)),
        ),
        (
          label: strings.firmwareTitle,
          onTap: () => context.go(AppPaths.deviceFirmware(deviceId)),
        ),
      ],
    );
  }
}
