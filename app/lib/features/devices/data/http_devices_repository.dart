import '../../../core/api/api.dart';
import '../../../core/api/http_call.dart';
import '../domain/devices_repository.dart';

class HttpDevicesRepository implements DevicesRepository {
  HttpDevicesRepository(AppApi api) : _devices = api.devices;

  final DevicesClient _devices;

  @override
  Future<PageResult<Device>> list({String? cursor}) => httpCall(() async {
    final page = await _devices.listDevices(cursor: cursor);
    return PageResult(page.items, nextCursor: page.nextCursor);
  });

  @override
  Future<PageResult<Device>> children(String id, {String? cursor}) =>
      httpCall(() async {
        final page = await _devices.listDeviceChildren(
          deviceId: id,
          cursor: cursor,
        );
        return PageResult(page.items, nextCursor: page.nextCursor);
      });

  @override
  Future<History> history(
    String id, {
    required String property,
    required DateTime from,
    int? width,
    int limit = 500,
  }) => httpCall(
    () => _devices.getDeviceHistory(
      deviceId: id,
      property: property,
      from: from.toUtc().toIso8601String(),
      width: width,
      limit: limit,
    ),
  );

  @override
  Future<Device> bind({required String activationCode, String? name}) {
    final key = newIdempotencyKey();
    return httpCall(
      () => _devices.bindDevice(
        idempotencyKey: key,
        body: BindDeviceRequest(activationCode: activationCode, name: name),
      ),
    );
  }

  @override
  Future<DeviceDetail> get(String id) =>
      httpCall(() => _devices.getDevice(deviceId: id));

  @override
  Future<DeviceDetail> update(
    String id, {
    String? name,
    String? agentId,
    VoiceLock? voiceLock,
  }) => httpCall(
    () => _devices.updateDevice(
      deviceId: id,
      body: DeviceUpdate(name: name, agentId: agentId, voiceLock: voiceLock),
    ),
  );

  @override
  Future<void> unbind(String id) =>
      httpCall(() => _devices.unbindDevice(deviceId: id));

  @override
  Future<DeviceShadow> shadow(String id) =>
      httpCall(() => _devices.getDeviceShadow(deviceId: id));

  @override
  Future<DeviceShadow> setProperties(String id, Map<String, Object?> values) =>
      httpCall(
        () => _devices.setDeviceProperties(
          deviceId: id,
          body: PropertyValues(values),
        ),
      );

  @override
  Future<List<ThingService>> services(String id) => httpCall(() async {
    final page = await _devices.listDeviceServices(deviceId: id, limit: 100);
    return page.items;
  });

  @override
  Future<Object?> invoke(
    String id,
    String serviceId,
    Map<String, Object?> arguments,
  ) {
    final key = newIdempotencyKey();
    return httpCall(() async {
      final answer = await _devices.invokeDeviceService(
        deviceId: id,
        serviceId: serviceId,
        idempotencyKey: key,
        body: InvokeServiceRequest(arguments: arguments),
      );
      return answer.result;
    });
  }

  @override
  Future<DeviceFirmware> firmware(String id) =>
      httpCall(() => _devices.getDeviceFirmware(deviceId: id));

  @override
  Future<DeviceFirmware> upgradeFirmware(String id) {
    final key = newIdempotencyKey();
    return httpCall(
      () => _devices.upgradeDeviceFirmware(deviceId: id, idempotencyKey: key),
    );
  }
}
