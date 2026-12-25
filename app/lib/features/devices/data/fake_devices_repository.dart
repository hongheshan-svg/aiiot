import '../../../core/api/api.dart';
import '../../../core/fake/fake_backend.dart';
import '../../../core/fake/fake_client.dart';
import '../../../core/fake/fake_seed.dart';
import '../domain/devices_repository.dart';

class FakeDevicesRepository implements DevicesRepository {
  const FakeDevicesRepository(this._client);

  final FakeClient _client;

  static void _requireOwner(FakeDevice device) {
    if (device.detail.bindingRole != BindingRole.owner) {
      throw ApiException.known(ErrorCode.deviceOwnerRequired, 403);
    }
  }

  static void _requireEnabled(FakeDevice device) {
    if (device.detail.status == DeviceStatus.disabled) {
      throw ApiException.known(ErrorCode.deviceDisabled, 409);
    }
  }

  @override
  Future<PageResult<Device>> list({String? cursor}) => _client.call(
    (backend, account) => backend.page([
      for (final device in account.devices) device.summary,
    ], cursor: cursor),
  );

  @override
  Future<Device> bind({required String activationCode, String? name}) =>
      _client.call((backend, account) {
        if (activationCode == FakeBackend.expiredActivationCode) {
          throw ApiException.known(ErrorCode.deviceActivationCodeExpired, 410);
        }
        if (activationCode == FakeBackend.boundActivationCode) {
          throw ApiException.known(ErrorCode.deviceAlreadyBound, 409);
        }
        final device = backend.waitingDevices.remove(activationCode);
        if (device == null) {
          throw ApiException.known(ErrorCode.deviceActivationCodeInvalid, 404);
        }
        final now = backend.now().toUtc();
        device.detail = device.detail.copyWith(
          name: name ?? device.detail.product.name,
          status: DeviceStatus.active,
          lastSeenAt: now,
          activatedAt: now,
        );
        account.devices.insert(0, device);
        return device.summary;
      });

  @override
  Future<DeviceDetail> get(String id) =>
      _client.call((backend, account) => account.device(id).detail);

  @override
  Future<DeviceDetail> update(String id, {String? name, String? agentId}) =>
      _client.call((backend, account) {
        final device = account.device(id);
        _requireOwner(device);
        if (name != null && (name.isEmpty || name.length > 32)) {
          throw ApiException(
            ErrorCode.requestValidationFailed.toJson(),
            status: 422,
            fields: const [FieldProblem('name', 'length')],
          );
        }
        final agent = agentId == null
            ? device.detail.agent
            : FakeSeed.summaryOf(backend.agent(account, agentId));
        return device.detail = device.detail.copyWith(
          name: name ?? device.detail.name,
          agent: agent,
        );
      });

  @override
  Future<void> unbind(String id) => _client.call((backend, account) {
    account.devices.remove(account.device(id));
    account.sessions.removeWhere((session) => session.deviceId == id);
  });

  @override
  Future<DeviceShadow> shadow(String id) =>
      _client.call((backend, account) => account.device(id).shadow);

  @override
  Future<DeviceShadow> setProperties(String id, Map<String, Object?> values) =>
      _client.call((backend, account) {
        final device = account.device(id);
        _requireEnabled(device);
        for (final key in values.keys) {
          final writable = device.detail.properties.any(
            (property) =>
                property.id == key && property.access == ThingPropertyAccess.rw,
          );
          if (!writable) {
            throw ApiException(
              ErrorCode.requestValidationFailed.toJson(),
              status: 422,
              fields: [FieldProblem(key, 'read_only')],
            );
          }
        }
        final shadow = device.shadow;
        // An online toy confirms at once; an offline one leaves it pending.
        final online = device.detail.online;
        return device.shadow = shadow.copyWith(
          reported: online ? {...shadow.reported, ...values} : shadow.reported,
          desired: online ? const {} : {...shadow.desired, ...values},
          version: shadow.version + 1,
          updatedAt: backend.now().toUtc(),
        );
      });

  @override
  Future<List<ThingService>> services(String id) =>
      _client.call((backend, account) => account.device(id).services);

  @override
  Future<Object?> invoke(
    String id,
    String serviceId,
    Map<String, Object?> arguments,
  ) => _client.call((backend, account) {
    final device = account.device(id);
    if (!device.services.any((service) => service.id == serviceId)) {
      throw ApiException.known(ErrorCode.deviceServiceNotFound, 404);
    }
    _requireEnabled(device);
    if (!device.detail.online) {
      throw ApiException.known(ErrorCode.deviceOffline, 409);
    }
    if (serviceId == 'self.get_device_status') return device.shadow.reported;
    // The setters take the property's name and value.
    device.shadow = device.shadow.copyWith(
      reported: {...device.shadow.reported, ...arguments},
      version: device.shadow.version + 1,
      updatedAt: backend.now().toUtc(),
    );
    return true;
  });

  @override
  Future<DeviceFirmware> firmware(String id) =>
      _client.call((backend, account) => account.device(id).firmware);
}
