import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../../core/api/api.dart';
import '../../../../core/api/api_providers.dart';
import '../../../../core/session/session_store.dart';
import '../domain/voices_repository.dart';
import 'fake_voices_repository.dart';
import 'http_voices_repository.dart';

final voicesRepositoryProvider = Provider<VoicesRepository>((ref) {
  // Another user must not see what was loaded for this one.
  ref.watch(currentUserIdProvider);
  return selectBackend(
    ref,
    fake: FakeVoicesRepository.new,
    http: HttpVoicesRepository.new,
  );
});

/// Every cloned voice of the user. There are few, so all pages are read.
Future<List<Voice>> readClonedVoices(VoicesRepository repository) async {
  final voices = <Voice>[];
  String? cursor;
  do {
    final page = await repository.mine(cursor: cursor);
    voices.addAll(page.items);
    cursor = page.nextCursor.isEmpty ? null : page.nextCursor;
  } while (cursor != null);
  return voices;
}

final clonedVoicesProvider = FutureProvider.autoDispose<List<Voice>>(
  (ref) => readClonedVoices(ref.watch(voicesRepositoryProvider)),
);
