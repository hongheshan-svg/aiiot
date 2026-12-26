import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../core/brand/brand_controller.dart';
import '../core/consent/consent_store.dart';
import '../core/i18n/core_strings.dart';
import '../core/modules/module_registry.dart';
import '../core/routing/app_paths.dart';
import '../core/routing/feature_routes.dart';
import '../core/session/session_store.dart';
import '../core/widgets/app_icons.dart';
import '../core/widgets/app_scaffold.dart';
import '../core/widgets/message_view.dart';
import '../features/alarms/alarms_routes.dart';
import '../features/auth/auth_routes.dart';
import '../features/consent/consent_routes.dart';
import '../features/devices/devices_routes.dart';
import '../features/profile/profile_routes.dart';
import '../features/push/push_routes.dart';
import 'sections.dart';
import 'shell.dart';

/// Features register their routes in their own `<feature>_routes.dart`, modules
/// in their module; this list changes only when a feature is added or removed.
/// Alarms come before devices: `/devices/alarms` is not a device.
List<FeatureRoutes> _features(ModuleRegistry modules) => [
  const ConsentRoutes(),
  const AuthRoutes(),
  const AlarmsRoutes(),
  DevicesRoutes(others: [const AlarmsRoutes(), ...modules.all]),
  ...modules.all,
  const ProfileRoutes(),
  const PushRoutes(),
];

/// The locations that need no session.
const _public = {AppPaths.login, AppPaths.register};

/// The `from` parameter if it is a location inside the app; it comes from the
/// address bar.
String? _from(GoRouterState state) {
  final from = state.uri.queryParameters['from'];
  return from != null && from.startsWith('/') && !from.startsWith('//')
      ? from
      : null;
}

/// Privacy consent first, then sign-in, then the app.
String? _redirect(SessionStore store, bool consented, GoRouterState state) {
  final location = state.matchedLocation;
  if (!consented) {
    if (location == AppPaths.consent) return null;
    final from = state.uri.toString();
    return Uri(
      path: AppPaths.consent,
      queryParameters: from == AppPaths.devices ? null : {'from': from},
    ).toString();
  }
  if (location == AppPaths.consent) return _from(state) ?? AppPaths.devices;
  final signedIn = store.current != null;
  if (signedIn && _public.contains(location)) {
    return _from(state) ?? AppPaths.devices;
  }
  if (!signedIn && !_public.contains(location)) {
    // After signing out on purpose the next user starts at the beginning.
    final remember =
        location != AppPaths.devices && store.lastEnd != SessionEnd.signedOut;
    return Uri(
      path: AppPaths.login,
      queryParameters: remember ? {'from': state.uri.toString()} : null,
    ).toString();
  }
  return null;
}

final routerProvider = Provider<GoRouter>((ref) {
  final store = ref.watch(sessionStoreProvider);
  final consent = ref.watch(consentStoreProvider);
  final features = _features(ref.watch(moduleRegistryProvider));
  late final GoRouter router;
  router = GoRouter(
    navigatorKey: rootNavigatorKey,
    initialLocation: AppPaths.devices,
    refreshListenable: Listenable.merge([store, consent]),
    redirect: (context, state) => _redirect(
      store,
      consent.covers(termsVersionOf(ref.read(brandProvider))),
      state,
    ),
    errorBuilder: (context, state) => const _NotFoundPage(),
    routes: [
      GoRoute(path: '/', redirect: (_, _) => AppPaths.devices),
      for (final feature in features) ...feature.root,
      StatefulShellRoute.indexedStack(
        parentNavigatorKey: rootNavigatorKey,
        builder: (context, state, shell) => AppShell(shell: shell),
        branches: [
          for (final section in appSections)
            StatefulShellBranch(routes: [_sectionRoute(section, features)]),
        ],
      ),
    ],
  );
  // A brand with new terms asks for consent again.
  ref.listen(brandProvider.select(termsVersionOf), (_, _) => router.refresh());
  ref.onDispose(router.dispose);
  return router;
});

GoRoute _sectionRoute(AppSection section, List<FeatureRoutes> features) =>
    GoRoute(
      path: section.path,
      builder: (_, _) => section.page,
      routes: [for (final feature in features) ...section.routesOf(feature)],
    );

class _NotFoundPage extends StatelessWidget {
  const _NotFoundPage();

  @override
  Widget build(BuildContext context) {
    final strings = CoreStrings.of(context);
    return AppScaffold(
      body: MessageView(
        icon: AppIcons.alert,
        message: strings.pageNotFound,
        actionLabel: strings.backHome,
        onAction: () => context.go(AppPaths.devices),
      ),
    );
  }
}
