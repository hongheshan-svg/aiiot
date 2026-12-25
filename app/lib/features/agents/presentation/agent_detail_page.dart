import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';

import '../../../core/routing/app_paths.dart';
import '../../../core/widgets/placeholder_page.dart';
import '../agents_strings.dart';

/// Placeholder. Will also delete own agents.
class AgentDetailPage extends StatelessWidget {
  const AgentDetailPage(this.agentId, {super.key});

  final String agentId;

  @override
  Widget build(BuildContext context) {
    final strings = AgentsStrings.of(context);
    return PlaceholderPage(
      title: strings.detail,
      message: strings.detailMessage,
      links: [
        (
          label: strings.edit,
          onTap: () => context.go(AppPaths.editAgent(agentId)),
        ),
      ],
    );
  }
}
