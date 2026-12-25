import 'package:go_router/go_router.dart';

import '../../../core/routing/feature_routes.dart';
import 'presentation/agent_detail_page.dart';
import 'presentation/agent_form_page.dart';
import 'presentation/voice_picker_page.dart';

class AgentsRoutes extends FeatureRoutes {
  const AgentsRoutes();

  /// Below the characters' page.
  List<RouteBase> get routes => [
    fullPage('new', (_) => const AgentFormPage()),
    fullPage('voices', (_) => const VoicePickerPage()),
    fullPage(
      ':agentId',
      (state) => AgentDetailPage(state.pathParameters['agentId']!),
      routes: [
        fullPage(
          'edit',
          (state) => AgentFormPage(agentId: state.pathParameters['agentId']),
        ),
      ],
    ),
  ];
}
