import '../../../../core/api/api.dart';

/// Which of the two consents: they are asked for and withdrawn apart.
enum WakeConsentKind { check, recording }

/// The wake word of one toy. Changes answer with what the server has then.
abstract interface class WakeRepository {
  Future<DeviceWakeWord> get(String deviceId);

  /// Null goes back to the product's default.
  Future<DeviceWakeWord> setSensitivity(String deviceId, String? level);

  /// [includeEarlier] counts for recordings only.
  Future<DeviceWakeWord> grant(
    String deviceId,
    WakeConsentKind kind, {
    required String version,
    bool includeEarlier = false,
  });

  /// For recordings this also deletes what was recorded.
  Future<void> revoke(String deviceId, WakeConsentKind kind);
}
