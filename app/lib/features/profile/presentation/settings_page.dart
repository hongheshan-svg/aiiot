import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';

import '../../../core/routing/app_paths.dart';
import '../../../core/widgets/placeholder_page.dart';
import '../profile_strings.dart';

/// Placeholder.
class SettingsPage extends StatelessWidget {
  const SettingsPage({super.key});

  @override
  Widget build(BuildContext context) {
    final strings = ProfileStrings.of(context);
    return PlaceholderPage(
      title: strings.settings,
      message: strings.settingsMessage,
      links: [
        (
          label: strings.deleteAccount,
          onTap: () => context.go(AppPaths.deleteAccount),
        ),
      ],
    );
  }
}
