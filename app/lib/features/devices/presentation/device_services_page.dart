import 'package:flutter/widgets.dart';

import '../../../core/widgets/placeholder_page.dart';
import '../devices_strings.dart';

/// Placeholder.
class DeviceServicesPage extends StatelessWidget {
  const DeviceServicesPage(this.deviceId, {super.key});

  final String deviceId;

  @override
  Widget build(BuildContext context) {
    final strings = DevicesStrings.of(context);
    return PlaceholderPage(
      title: strings.servicesTitle,
      message: strings.servicesPlaceholder,
    );
  }
}
