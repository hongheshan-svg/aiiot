import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../../core/routing/app_paths.dart';
import '../../../core/session/session_store.dart';
import '../../../core/widgets/placeholder_page.dart';
import '../../auth/data/auth_service.dart';
import '../profile_strings.dart';

/// Third tab. Placeholder, except that signing out works.
class ProfilePage extends ConsumerWidget {
  const ProfilePage({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final strings = ProfileStrings.of(context);
    return PlaceholderPage(
      title: ref.watch(currentUserProvider)?.nickname ?? strings.title,
      message: strings.message,
      tabRoot: true,
      links: [
        (label: strings.edit, onTap: () => context.go(AppPaths.editProfile)),
        (label: strings.settings, onTap: () => context.go(AppPaths.settings)),
        (label: strings.legal, onTap: () => context.go(AppPaths.legal)),
        (label: strings.signOut, onTap: ref.read(authServiceProvider).signOut),
      ],
    );
  }
}
