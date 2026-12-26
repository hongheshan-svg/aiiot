import 'package:go_router/go_router.dart';

import '../../core/routing/feature_routes.dart';
import 'presentation/alarms_page.dart';

class AlarmsRoutes extends FeatureRoutes {
  const AlarmsRoutes();

  // Before `:deviceId`, which would take `alarms` for a device.
  @override
  List<RouteBase> get devicesTab => [
    fullPage(
      'alarms',
      (state) => AlarmsPage(highlight: state.uri.queryParameters['alarm']),
    ),
  ];

  @override
  List<RouteBase> get underDevice => [
    fullPage(
      'alarms',
      (state) => AlarmsPage(
        deviceId: state.pathParameters['deviceId'],
        highlight: state.uri.queryParameters['alarm'],
      ),
    ),
  ];
}
