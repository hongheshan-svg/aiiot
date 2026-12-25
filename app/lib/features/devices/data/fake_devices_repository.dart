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

  /// The lock reads off while the feature is off.
  static VoiceLock _lock(FakeBackend backend, VoiceLock stored) =>
      backend.voiceprint ? stored : VoiceLock.off;

  static DeviceDetail _detail(FakeBackend backend, FakeDevice device) => device
      .detail
      .copyWith(voiceLock: _lock(backend, device.detail.voiceLock));

  @override
  Future<PageResult<Device>> list({String? cursor}) => _client.call(
    (backend, account) => backend.page([
      for (final device in account.devices)
        device.summary.copyWith(
          voiceLock: _lock(backend, device.detail.voiceLock),
        ),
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
        // The same owner sending the code again gets the same toy.
        final again = account.devices
            .where((d) => d.activationCode == activationCode)
            .firstOrNull;
        if (again != null) return again.summary;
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
        device.activationCode = activationCode;
        account.devices.insert(0, device);
        return device.summary;
      });

  @override
  Future<DeviceDetail> get(String id) =>
      _client.call((backend, account) => _detail(backend, account.device(id)));

  @override
  Future<DeviceDetail> update(
    String id, {
    String? name,
    String? agentId,
    VoiceLock? voiceLock,
  }) => _client.call((backend, account) {
    final device = account.device(id);
    _requireOwner(device);
    if (name != null && (name.isEmpty || name.length > 32)) {
      throw ApiException(
        ErrorCode.requestValidationFailed.toJson(),
        status: 422,
        fields: const [FieldProblem('name', 'length')],
      );
    }
    if (voiceLock != null && voiceLock != VoiceLock.off) {
      if (!backend.voiceprint) {
        throw ApiException.known(ErrorCode.appFeatureDisabled, 403);
      }
      if (!backend.hasVoiceprint(account)) {
        throw ApiException.known(
          ErrorCode.deviceVoiceLockRequiresVoiceprint,
          409,
        );
      }
    }
    final agent = agentId == null
        ? device.detail.agent
        : FakeSeed.summaryOf(backend.agent(account, agentId));
    device.detail = device.detail.copyWith(
      name: name ?? device.detail.name,
      agent: agent,
      voiceLock: voiceLock ?? device.detail.voiceLock,
    );
    return _detail(backend, device);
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
        // Writing a property again forgets why it failed before.
        final failed = {...?shadow.failed}
          ..removeWhere((key, _) => values.containsKey(key));
        if (online && device.refusesControl) {
          for (final key in values.keys) {
            failed[key] = PropertyFailure(
              code: device.refusalCode,
              at: backend.now().toUtc(),
            );
          }
          return device.shadow = shadow.copyWith(
            failed: failed,
            version: shadow.version + 1,
            updatedAt: backend.now().toUtc(),
          );
        }
        return device.shadow = shadow.copyWith(
          failed: failed.isEmpty ? null : failed,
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
      _client.call((backend, account) {
        final device = account.device(id);
        if (device.firmwareUnavailable) {
          throw ApiException.known(ErrorCode.firmwareUnavailable, 409);
        }
        return backend.firmware(device);
      });

  @override
  Future<DeviceFirmware> upgradeFirmware(String id) =>
      _client.call((backend, account) {
        final device = account.device(id);
        _requireOwner(device);
        _requireEnabled(device);
        if (device.firmwareUnavailable) {
          throw ApiException.known(ErrorCode.firmwareUnavailable, 409);
        }
        final firmware = backend.firmware(device);
        if (firmware.available == null) {
          throw ApiException.known(ErrorCode.firmwareNothingToUpgrade, 409);
        }
        if (firmware.upgradeStatus == FirmwareUpgradeStatus.pending ||
            firmware.upgradeStatus == FirmwareUpgradeStatus.downloading) {
          throw ApiException.known(ErrorCode.firmwareUpgradeInProgress, 409);
        }
        device.upgradeStarted = backend.now();
        return device.firmware = firmware.copyWith(
          upgradeStatus: FirmwareUpgradeStatus.pending,
        );
      });
}
