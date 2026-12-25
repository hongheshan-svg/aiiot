import 'package:flutter/widgets.dart';

import '../../../core/widgets/placeholder_page.dart';
import '../profile_strings.dart';

/// Placeholder.
class DeleteAccountPage extends StatelessWidget {
  const DeleteAccountPage({super.key});

  @override
  Widget build(BuildContext context) {
    final strings = ProfileStrings.of(context);
    return PlaceholderPage(
      title: strings.deleteAccount,
      message: strings.deleteAccountMessage,
    );
  }
}
