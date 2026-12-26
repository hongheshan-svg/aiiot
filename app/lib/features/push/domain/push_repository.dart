import '../../../core/push/push_models.dart';

/// Pushes of the signed-in user. Every method throws [ApiException].
abstract interface class PushRepository {
  /// Creates or updates this installation.
  Future<void> register(String installationId, PushPhone phone);

  /// Succeeds for one that is not registered.
  Future<void> unregister(String installationId);

  Future<PushPreferences> preferences();

  Future<PushPreferences> update(PushPreferencesPatch patch);

  Future<void> setMuted(String deviceId, {required bool muted});
}
