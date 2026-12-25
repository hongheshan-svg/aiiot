import 'package:flutter/widgets.dart';

import '../../../core/widgets/placeholder_page.dart';
import '../agents_strings.dart';

/// Placeholder. Will pop with the id of the chosen voice.
class VoicePickerPage extends StatelessWidget {
  const VoicePickerPage({super.key});

  @override
  Widget build(BuildContext context) {
    final strings = AgentsStrings.of(context);
    return PlaceholderPage(
      title: strings.voices,
      message: strings.voicesMessage,
    );
  }
}
