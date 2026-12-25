import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../core/i18n/core_strings.dart';
import '../core/routing/app_paths.dart';
import '../core/routing/feature_routes.dart';
import '../core/widgets/app_icons.dart';
import '../features/agents/presentation/agents_page.dart';
import '../features/devices/presentation/devices_page.dart';
import '../features/profile/presentation/profile_page.dart';

/// A main page with the pages below it.
class AppSection {
  const AppSection({
    required this.path,
    required this.page,
    required this.routesOf,
    required this.icon,
    required this.label,
    this.isTab = true,
  });

  final String path;
  final Widget page;

  /// Picks the routes a feature adds below [path].
  final List<RouteBase> Function(FeatureRoutes feature) routesOf;
  final AppIcons icon;
  final String Function(CoreStrings strings) label;

  /// False takes the section out of the bottom bar. Its locations keep working
  /// and open full-screen.
  final bool isTab;
}

/// The one place that decides which tabs there are, and in what order.
final appSections = [
  AppSection(
    path: AppPaths.devices,
    page: const DevicesPage(),
    routesOf: (feature) => feature.devicesTab,
    icon: AppIcons.home,
    label: (strings) => strings.tabHome,
  ),
  AppSection(
    path: AppPaths.agents,
    page: const AgentsPage(),
    routesOf: (feature) => feature.agentsTab,
    icon: AppIcons.sparkle,
    label: (strings) => strings.tabAgents,
    // Reached from a device, not from the bottom bar.
    isTab: false,
  ),
  AppSection(
    path: AppPaths.profile,
    page: const ProfilePage(),
    routesOf: (feature) => feature.profileTab,
    icon: AppIcons.user,
    label: (strings) => strings.tabProfile,
  ),
];
