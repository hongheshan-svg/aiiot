import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:package_info_plus/package_info_plus.dart';

import '../../../core/api/api.dart';
import '../../../core/session/session_store.dart';
import '../../devices/data/devices_repository_provider.dart';
import '../data/profile_repository_provider.dart';

/// Reads the account from the server and updates the session with it. Pages
/// show the session's user, so this only tells whether that is up to date.
final profileProvider = FutureProvider.autoDispose<User>((ref) async {
  final user = await ref.watch(profileRepositoryProvider).get();
  if (ref.mounted) await ref.read(sessionStoreProvider).updateUser(user);
  return user;
});

/// How many devices the user has; the list has no total, so all pages are read.
final deviceCountProvider = FutureProvider.autoDispose<int>((ref) async {
  final repository = ref.watch(devicesRepositoryProvider);
  var count = 0;
  String? cursor;
  do {
    final page = await repository.list(cursor: cursor);
    count += page.items.length;
    cursor = page.nextCursor.isEmpty ? null : page.nextCursor;
  } while (cursor != null);
  return count;
});

final appVersionProvider = FutureProvider<String>(
  (ref) async => (await PackageInfo.fromPlatform()).version,
);
