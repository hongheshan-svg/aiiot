import 'package:go_router/go_router.dart';

import '../../core/routing/feature_routes.dart';
import 'presentation/notifications_page.dart';
import 'presentation/time_zone_page.dart';

class PushRoutes extends FeatureRoutes {
  const PushRoutes();

  @override
  List<RouteBase> get profileTab => [
    fullPage(
      'notifications',
      (_) => const NotificationsPage(),
      routes: [fullPage('time-zone', (_) => const TimeZonePage())],
    ),
  ];
}
