import 'package:flutter/widgets.dart';

import '../../../core/widgets/placeholder_page.dart';
import '../profile_strings.dart';

/// Placeholder.
class EditProfilePage extends StatelessWidget {
  const EditProfilePage({super.key});

  @override
  Widget build(BuildContext context) {
    final strings = ProfileStrings.of(context);
    return PlaceholderPage(title: strings.edit, message: strings.editMessage);
  }
}
