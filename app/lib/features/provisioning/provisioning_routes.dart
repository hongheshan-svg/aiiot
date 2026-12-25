import 'package:go_router/go_router.dart';

import '../../core/routing/app_paths.dart';
import '../../core/routing/feature_routes.dart';

/// Wi-Fi setup is a step of adding a toy for now; this address leads there.
/// Setup over Bluetooth will add its own pages here.
class ProvisioningRoutes extends FeatureRoutes {
  const ProvisioningRoutes();

  @override
  List<RouteBase> get root => [
    GoRoute(
      path: AppPaths.provisioning,
      redirect: (_, _) => '${AppPaths.bindDevice}?step=guide',
    ),
  ];
}
