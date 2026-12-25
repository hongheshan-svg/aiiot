import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../core/i18n/core_strings.dart';
import '../core/routing/app_paths.dart';
import '../core/routing/feature_routes.dart';
import '../core/session/session_store.dart';
import '../core/widgets/message_view.dart';
import '../features/agents/agents_routes.dart';
import '../features/auth/auth_routes.dart';
import '../features/chats/chats_routes.dart';
import '../features/devices/devices_routes.dart';
import '../features/profile/profile_routes.dart';
import '../features/provisioning/provisioning_routes.dart';
import 'sections.dart';
import 'shell.dart';

/// Features register their routes in their own `<feature>_routes.dart`; this
/// list changes only when a feature is added or removed.
const _features = <FeatureRoutes>[
  AuthRoutes(),
  DevicesRoutes(others: [ChatsRoutes()]),
  ChatsRoutes(),
  AgentsRoutes(),
  ProfileRoutes(),
  ProvisioningRoutes(),
];

/// The locations that need no session.
const _public = {AppPaths.login, AppPaths.register};

String? _redirect(SessionStore store, GoRouterState state) {
  final location = state.matchedLocation;
  final signedIn = store.current != null;
  if (signedIn && _public.contains(location)) {
    // Only locations inside the app; the parameter comes from the address bar.
    final from = state.uri.queryParameters['from'];
    return from != null && from.startsWith('/') && !from.startsWith('//')
        ? from
        : AppPaths.devices;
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
  final router = GoRouter(
    navigatorKey: rootNavigatorKey,
    initialLocation: AppPaths.devices,
    refreshListenable: store,
    redirect: (context, state) => _redirect(store, state),
    errorBuilder: (context, state) => const _NotFoundPage(),
    routes: [
      GoRoute(path: '/', redirect: (_, _) => AppPaths.devices),
      for (final feature in _features) ...feature.root,
      for (final section in appSections)
        if (!section.isTab) _sectionRoute(section),
      StatefulShellRoute.indexedStack(
        parentNavigatorKey: rootNavigatorKey,
        builder: (context, state, shell) => AppShell(shell: shell),
        branches: [
          for (final section in appSections)
            if (section.isTab)
              StatefulShellBranch(routes: [_sectionRoute(section)]),
        ],
      ),
    ],
  );
  ref.onDispose(router.dispose);
  return router;
});

GoRoute _sectionRoute(AppSection section) => GoRoute(
  path: section.path,
  builder: (_, _) => section.page,
  routes: [for (final feature in _features) ...section.routesOf(feature)],
);

class _NotFoundPage extends StatelessWidget {
  const _NotFoundPage();

  @override
  Widget build(BuildContext context) {
    final strings = CoreStrings.of(context);
    return Scaffold(
      body: MessageView(
        title: strings.pageNotFound,
        action: FilledButton(
          onPressed: () => context.go(AppPaths.devices),
          child: Text(strings.backHome),
        ),
      ),
    );
  }
}
