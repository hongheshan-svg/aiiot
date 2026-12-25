import 'package:go_router/go_router.dart';

import '../../core/routing/app_paths.dart';
import '../../core/routing/feature_routes.dart';
import 'presentation/consent_page.dart';

class ConsentRoutes extends FeatureRoutes {
  const ConsentRoutes();

  @override
  List<RouteBase> get root => [
    fullPage(AppPaths.consent, (_) => const ConsentPage()),
  ];
}
