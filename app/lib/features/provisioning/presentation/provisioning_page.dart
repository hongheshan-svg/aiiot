import 'package:flutter/widgets.dart';

import '../../../core/widgets/placeholder_page.dart';
import '../provisioning_strings.dart';

/// Placeholder. Will guide through the toy's Wi-Fi hotspot setup.
class ProvisioningPage extends StatelessWidget {
  const ProvisioningPage({super.key});

  @override
  Widget build(BuildContext context) {
    final strings = ProvisioningStrings.of(context);
    return PlaceholderPage(title: strings.title, message: strings.message);
  }
}
