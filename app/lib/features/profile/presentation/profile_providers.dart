import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:package_info_plus/package_info_plus.dart';

import '../../../core/api/api.dart';
import '../../../core/session/session_store.dart';
import '../data/profile_repository_provider.dart';

/// Reads the account from the server and updates the session with it. Pages
/// show the session's user, so this only tells whether that is up to date.
final profileProvider = FutureProvider.autoDispose<User>((ref) async {
  final user = await ref.watch(profileRepositoryProvider).get();
  if (ref.mounted) await ref.read(sessionStoreProvider).updateUser(user);
  return user;
});

final appVersionProvider = FutureProvider<String>(
  (ref) async => (await PackageInfo.fromPlatform()).version,
);
