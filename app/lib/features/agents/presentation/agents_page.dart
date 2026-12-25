import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';

import '../../../core/fake/fake_seed.dart';
import '../../../core/routing/app_paths.dart';
import '../../../core/widgets/placeholder_page.dart';
import '../agents_strings.dart';

/// Second tab. Placeholder: will list templates and own agents.
class AgentsPage extends StatelessWidget {
  const AgentsPage({super.key});

  @override
  Widget build(BuildContext context) {
    final strings = AgentsStrings.of(context);
    return PlaceholderPage(
      title: strings.title,
      message: strings.listMessage,
      links: [
        (label: strings.create, onTap: () => context.go(AppPaths.createAgent)),
        (
          label: strings.sampleAgent,
          onTap: () => context.go(AppPaths.agent(FakeSeed.explorerId)),
        ),
      ],
    );
  }
}
