import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../../core/api/api.dart';
import '../../../../core/api/api_providers.dart';
import '../../../../core/session/session_store.dart';
import '../../../../features/devices/data/devices_repository_provider.dart';
import '../domain/wake_repository.dart';
import 'fake_wake_repository.dart';
import 'http_wake_repository.dart';

final fakeWakeStoreProvider = Provider<FakeWakeStore>((ref) => FakeWakeStore());

final wakeRepositoryProvider = Provider<WakeRepository>((ref) {
  // Another user must not see what was loaded for this one.
  ref.watch(currentUserIdProvider);
  return selectBackend(
    ref,
    fake: (client) =>
        FakeWakeRepository(client, ref.watch(fakeWakeStoreProvider)),
    http: HttpWakeRepository.new,
  );
});

/// The wake word of a toy; null when the server offers none for it.
class WakeController extends AsyncNotifier<DeviceWakeWord?> {
  WakeController(this.id);

  final String id;

  @override
  Future<DeviceWakeWord?> build() => _read(ref.watch(wakeRepositoryProvider));

  Future<DeviceWakeWord?> _read(WakeRepository repository) async {
    try {
      return await repository.get(id);
    } on ApiException catch (error) {
      // A toy without one, or a server that knows nothing of them.
      if (error.matches(ErrorCode.wakeWordUnsupported) || error.status == 404) {
        return null;
      }
      rethrow;
    }
  }

  void _show(DeviceWakeWord? wake) {
    if (ref.mounted) state = AsyncData(wake);
  }

  /// Reloads, keeping what is shown and throwing when that fails.
  Future<void> refresh() async =>
      _show(await _read(ref.read(wakeRepositoryProvider)));

  Future<void> setSensitivity(String? level) async =>
      _show(await ref.read(wakeRepositoryProvider).setSensitivity(id, level));

  Future<void> grant(
    WakeConsentKind kind, {
    required String version,
    String? provider,
    bool includeEarlier = false,
  }) async => _show(
    await ref
        .read(wakeRepositoryProvider)
        .grant(
          id,
          kind,
          version: version,
          provider: provider,
          includeEarlier: includeEarlier,
        ),
  );

  Future<void> revoke(WakeConsentKind kind) async {
    await ref.read(wakeRepositoryProvider).revoke(id, kind);
    await refresh();
  }
}

final wakeProvider = AsyncNotifierProvider.autoDispose
    .family<WakeController, DeviceWakeWord?, String>(WakeController.new);

/// Whether any toy of the user has recordings, which deleting the account
/// removes. A toy that cannot be asked does not count.
final keptRecordingsProvider = FutureProvider.autoDispose.family<bool, String>((
  ref,
  moduleName,
) async {
  final devices = ref.watch(devicesRepositoryProvider);
  final wakes = ref.watch(wakeRepositoryProvider);
  String? cursor;
  do {
    final page = await devices.list(cursor: cursor);
    for (final device in page.items) {
      if (device.display.module != moduleName ||
          device.bindingRole != BindingRole.owner) {
        continue;
      }
      try {
        if ((await wakes.get(device.id)).recording.count > 0) return true;
      } on ApiException {
        continue;
      }
    }
    cursor = page.nextCursor.isEmpty ? null : page.nextCursor;
  } while (cursor != null);
  return false;
});
