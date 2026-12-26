import '../../../core/api/api.dart';

/// Pushes of the signed-in user. Every method throws [ApiException].
abstract interface class PushRepository {
  /// Creates or updates this installation.
  Future<void> register(
    String installationId,
    PushPhoneRegistration$Request phone,
  );

  /// Succeeds for one that is not registered.
  Future<void> unregister(String installationId);

  Future<PushPreferences> preferences();

  /// Changes only what [update] gives.
  Future<PushPreferences> update(PushPreferencesUpdate update);

  Future<void> setMuted(String deviceId, {required bool muted});
}
