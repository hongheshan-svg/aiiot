import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../core/i18n/core_strings.dart';
import '../core/routing/app_paths.dart';
import '../core/routing/feature_routes.dart';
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
    required this.selectedIcon,
    required this.label,
    this.isTab = true,
  });

  final String path;
  final Widget page;

  /// Picks the routes a feature adds below [path].
  final List<RouteBase> Function(FeatureRoutes feature) routesOf;
  final IconData icon;
  final IconData selectedIcon;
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
    icon: Icons.smart_toy_outlined,
    selectedIcon: Icons.smart_toy_rounded,
    label: (strings) => strings.tabDevices,
  ),
  AppSection(
    path: AppPaths.agents,
    page: const AgentsPage(),
    routesOf: (feature) => feature.agentsTab,
    icon: Icons.theater_comedy_outlined,
    selectedIcon: Icons.theater_comedy_rounded,
    label: (strings) => strings.tabAgents,
  ),
  AppSection(
    path: AppPaths.profile,
    page: const ProfilePage(),
    routesOf: (feature) => feature.profileTab,
    icon: Icons.person_outline_rounded,
    selectedIcon: Icons.person_rounded,
    label: (strings) => strings.tabProfile,
  ),
];
