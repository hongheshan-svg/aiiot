import '../../../core/api/api.dart';

/// The user's devices. Every method throws [ApiException].
abstract interface class DevicesRepository {
  Future<PageResult<Device>> list({String? cursor});

  /// The devices behind a gateway.
  Future<PageResult<Device>> children(String id, {String? cursor});

  /// History of one property from [from] to now: the newest [limit] samples, or
  /// with [width] one bucket per that many seconds.
  Future<History> history(
    String id, {
    required String property,
    required DateTime from,
    int? width,
    int limit = 500,
  });

  /// Binds the device of [activationCode]: the six digits a device announces,
  /// or a claim code.
  Future<Device> bind({required String activationCode, String? name});

  Future<DeviceDetail> get(String id);

  /// Changes only the given fields.
  Future<DeviceDetail> update(
    String id, {
    String? name,
    String? agentId,
    VoiceLock? voiceLock,
  });

  Future<void> unbind(String id);

  /// Current property values, under the ids of [DeviceDetail.properties].
  Future<DeviceShadow> shadow(String id);

  /// Works for an offline device too; the values are applied later.
  Future<DeviceShadow> setProperties(String id, Map<String, Object?> values);

  Future<List<ThingService>> services(String id);

  /// Returns the device's answer, any JSON value.
  Future<Object?> invoke(
    String id,
    String serviceId,
    Map<String, Object?> arguments,
  );

  Future<DeviceFirmware> firmware(String id);

  /// Upgrades to the release `firmware` offers. Owner only.
  Future<DeviceFirmware> upgradeFirmware(String id);
}
