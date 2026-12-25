import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';

import '../../../core/routing/app_paths.dart';
import '../../../core/widgets/placeholder_page.dart';
import '../agents_strings.dart';

/// Placeholder. Creates an agent, or edits the one with [agentId].
class AgentFormPage extends StatelessWidget {
  const AgentFormPage({this.agentId, super.key});

  final String? agentId;

  @override
  Widget build(BuildContext context) {
    final strings = AgentsStrings.of(context);
    return PlaceholderPage(
      title: agentId == null ? strings.create : strings.edit,
      message: strings.formMessage,
      links: [
        (label: strings.voices, onTap: () => context.push(AppPaths.pickVoice)),
      ],
    );
  }
}
