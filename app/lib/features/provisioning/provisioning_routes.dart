import 'package:go_router/go_router.dart';

import '../../core/routing/app_paths.dart';
import '../../core/routing/feature_routes.dart';
import 'presentation/provisioning_page.dart';

class ProvisioningRoutes extends FeatureRoutes {
  const ProvisioningRoutes();

  @override
  List<RouteBase> get root => [
    fullPage(AppPaths.provisioning, (_) => const ProvisioningPage()),
  ];
}
