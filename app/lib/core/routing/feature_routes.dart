import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';

/// Pages that cover the bottom navigation bar live on this navigator.
final rootNavigatorKey = GlobalKey<NavigatorState>();

/// What one feature adds to the router.
///
/// `lib/app/router.dart` collects these once; a feature changes its routes only
/// in its own `<feature>_routes.dart`.
abstract class FeatureRoutes {
  const FeatureRoutes();

  /// Absolute locations outside the tabs.
  List<RouteBase> get root => const [];

  /// Locations relative to `/devices`, `/agents` and `/profile`. Going to one
  /// puts the tab's first page below it, so back always works.
  List<RouteBase> get devicesTab => const [];
  List<RouteBase> get agentsTab => const [];
  List<RouteBase> get profileTab => const [];

  /// Locations relative to `/devices/:deviceId`, for features about one device.
  List<RouteBase> get underDevice => const [];
}

/// A route whose page covers the bottom navigation bar.
///
/// In a list, put fixed paths before paths starting with a parameter.
GoRoute fullPage(
  String path,
  Widget Function(GoRouterState state) page, {
  List<RouteBase> routes = const [],
}) => GoRoute(
  path: path,
  parentNavigatorKey: rootNavigatorKey,
  builder: (context, state) => page(state),
  routes: routes,
);
