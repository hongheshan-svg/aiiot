import 'package:go_router/go_router.dart';

import '../../core/routing/app_paths.dart';
import '../../core/routing/feature_routes.dart';
import 'presentation/login_page.dart';
import 'presentation/register_page.dart';

class AuthRoutes extends FeatureRoutes {
  const AuthRoutes();

  @override
  List<RouteBase> get root => [
    fullPage(AppPaths.login, (_) => const LoginPage()),
    fullPage(AppPaths.register, (_) => const RegisterPage()),
  ];
}
