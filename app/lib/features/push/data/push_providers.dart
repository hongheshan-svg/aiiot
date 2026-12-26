import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/api/api_providers.dart';
import '../../../core/config/app_config.dart';
import '../../../core/push/push_gateway.dart';
import '../../../core/push/push_models.dart';
import '../../../core/session/session_store.dart';
import '../domain/push_repository.dart';
import 'fake_push_repository.dart';
import 'http_push_repository.dart';

final pushRepositoryProvider = Provider<PushRepository>((ref) {
  ref.watch(currentUserIdProvider);
  return ref.watch(appConfigProvider).isFake
      ? FakePushRepository(ref.watch(fakeClientProvider))
      : HttpPushRepository(ref.watch(apiDioProvider));
});

/// What the system allows. Read again when the app comes back to the front.
class PushPermissionController extends AsyncNotifier<PushPermission> {
  @override
  Future<PushPermission> build() => ref.watch(pushGatewayProvider).permission();

  Future<void> refresh() async {
    final permission = await ref.read(pushGatewayProvider).permission();
    if (ref.mounted) state = AsyncData(permission);
  }

  Future<PushPermission> request() async {
    final permission = await ref.read(pushGatewayProvider).requestPermission();
    if (ref.mounted) state = AsyncData(permission);
    return permission;
  }
}

final pushPermissionProvider =
    AsyncNotifierProvider<PushPermissionController, PushPermission>(
      PushPermissionController.new,
    );

class PushPreferencesController extends AsyncNotifier<PushPreferences> {
  @override
  Future<PushPreferences> build() =>
      ref.watch(pushRepositoryProvider).preferences();

  /// Changes are sent one at a time, so that answers arrive in order.
  Future<void> _queue = Future.value();

  Future<void> _serially(Future<void> Function() change) {
    final done = _queue.then((_) => change());
    _queue = done.catchError((Object _) {});
    return done;
  }

  Future<void> change(PushPreferencesPatch patch) {
    final repository = ref.read(pushRepositoryProvider);
    return _serially(() async {
      final answer = await repository.update(patch);
      if (ref.mounted) state = AsyncData(answer);
    });
  }

  Future<void> setMuted(String deviceId, {required bool muted}) {
    final repository = ref.read(pushRepositoryProvider);
    return _serially(() async {
      await repository.setMuted(deviceId, muted: muted);
      final current = state.value;
      if (!ref.mounted || current == null) return;
      state = AsyncData(
        current.copyWith(
          mutedDeviceIds: [
            for (final id in current.mutedDeviceIds)
              if (id != deviceId) id,
            if (muted) deviceId,
          ],
        ),
      );
    });
  }
}

final pushPreferencesProvider =
    AsyncNotifierProvider.autoDispose<
      PushPreferencesController,
      PushPreferences
    >(PushPreferencesController.new);
