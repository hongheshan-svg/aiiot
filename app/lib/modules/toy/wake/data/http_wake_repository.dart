import '../../../../core/api/api.dart';
import '../../../../core/api/http_call.dart';
import '../domain/wake_repository.dart';

class HttpWakeRepository implements WakeRepository {
  HttpWakeRepository(AppApi api) : _devices = api.devices;

  final DevicesClient _devices;

  @override
  Future<DeviceWakeWord> get(String deviceId) =>
      httpCall(() => _devices.getDeviceWakeWord(deviceId: deviceId));

  @override
  Future<DeviceWakeWord> setSensitivity(String deviceId, String? level) =>
      httpCall(
        () => _devices.setDeviceWakeSensitivity(
          deviceId: deviceId,
          body: WakeSensitivityRequest(
            sensitivity: level == null
                ? null
                : WakeSensitivityRequestSensitivity.fromJson(level),
          ),
        ),
      );

  @override
  Future<DeviceWakeWord> grant(
    String deviceId,
    WakeConsentKind kind, {
    required String version,
    String? provider,
    bool includeEarlier = false,
  }) => httpCall(
    () => switch (kind) {
      WakeConsentKind.check => _devices.grantWakeCheckConsent(
        deviceId: deviceId,
        body: WakeCheckConsentRequest(
          version: version,
          provider: provider ?? '',
        ),
      ),
      WakeConsentKind.recording => _devices.grantWakeRecordingConsent(
        deviceId: deviceId,
        body: WakeRecordingConsentRequest(
          version: version,
          includeEarlier: includeEarlier,
        ),
      ),
    },
  );

  @override
  Future<void> revoke(String deviceId, WakeConsentKind kind) => httpCall(
    () => switch (kind) {
      WakeConsentKind.check => _devices.revokeWakeCheckConsent(
        deviceId: deviceId,
      ),
      WakeConsentKind.recording => _devices.revokeWakeRecordingConsent(
        deviceId: deviceId,
      ),
    },
  );
}
