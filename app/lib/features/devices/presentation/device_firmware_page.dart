import 'package:flutter/widgets.dart';

import '../../../core/widgets/placeholder_page.dart';
import '../devices_strings.dart';

/// Placeholder.
class DeviceFirmwarePage extends StatelessWidget {
  const DeviceFirmwarePage(this.deviceId, {super.key});

  final String deviceId;

  @override
  Widget build(BuildContext context) {
    final strings = DevicesStrings.of(context);
    return PlaceholderPage(
      title: strings.firmwareTitle,
      message: strings.firmwarePlaceholder,
    );
  }
}
