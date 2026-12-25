import 'package:go_router/go_router.dart';

import '../../core/routing/feature_routes.dart';
import 'presentation/delete_account_page.dart';
import 'presentation/edit_profile_page.dart';
import 'presentation/legal_page.dart';
import 'presentation/settings_page.dart';

class ProfileRoutes extends FeatureRoutes {
  const ProfileRoutes();

  @override
  List<RouteBase> get profileTab => [
    fullPage('edit', (_) => const EditProfilePage()),
    fullPage(
      'settings',
      (_) => const SettingsPage(),
      routes: [fullPage('delete-account', (_) => const DeleteAccountPage())],
    ),
    fullPage('legal', (_) => const LegalPage()),
  ];
}
