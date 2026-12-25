import 'package:go_router/go_router.dart';

import '../../../core/routing/feature_routes.dart';
import 'presentation/device_sessions_page.dart';
import 'presentation/session_messages_page.dart';

class ChatsRoutes extends FeatureRoutes {
  const ChatsRoutes();

  @override
  List<RouteBase> get underDevice => [
    fullPage(
      'sessions',
      (state) => DeviceSessionsPage(state.pathParameters['deviceId']!),
      routes: [
        fullPage(
          ':sessionId',
          (state) => SessionMessagesPage(
            deviceId: state.pathParameters['deviceId']!,
            sessionId: state.pathParameters['sessionId']!,
          ),
        ),
      ],
    ),
  ];
}
