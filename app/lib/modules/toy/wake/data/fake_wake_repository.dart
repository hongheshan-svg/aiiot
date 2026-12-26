import '../../../../core/api/api.dart';
import '../../../../core/fake/fake_backend.dart';
import '../../../../core/fake/fake_client.dart';
import '../domain/wake_repository.dart';

/// What the sample server has configured and keeps per toy. Tests change it.
class FakeWakeStore {
  /// The versions of the two consent texts; null: not offered.
  String? recordingVersion = 'demo-1';
  String? checkVersion = 'demo-1';

  /// Whether the product has the cloud check on.
  bool productCheck = true;
  String? providerId = 'demo';
  String? providerName = '演示语音服务';
  int retentionDays = 180;
  String? phrase = '你好小伴';
  String defaultSensitivity = 'medium';

  /// Whether the firmware takes the sensitivity.
  bool applied = false;

  /// Keyed by the device itself: one that is added again starts over.
  final _toys = Expando<FakeToyWake>();

  FakeToyWake toy(FakeDevice device) => _toys[device] ??= FakeToyWake();
}

class FakeToyWake {
  String? chosen;

  /// What the cloud check was agreed to: the text and the provider.
  (String, String?)? check;

  /// What recording was agreed to, and whether it covers earlier recordings.
  (String, bool)? recording;

  /// The text each kept recording was made under.
  final List<String> recordings = [];
}

class FakeWakeRepository implements WakeRepository {
  const FakeWakeRepository(this._client, this._store);

  final FakeClient _client;
  final FakeWakeStore _store;

  Future<T> _call<T>(
    String id,
    T Function(FakeDevice device, FakeToyWake toy, bool owner) action, {
    bool ownerOnly = true,
  }) => _client.call((backend, account) {
    final device = account.device(id);
    if (!device.detail.product.capabilities.contains('voice')) {
      throw ApiException.known(ErrorCode.wakeWordUnsupported, 409);
    }
    final owner = device.detail.bindingRole == BindingRole.owner;
    if (ownerOnly && !owner) {
      throw ApiException.known(ErrorCode.deviceOwnerRequired, 403);
    }
    return action(device, _store.toy(device), owner);
  });

  DeviceWakeWord _view(FakeToyWake toy, bool owner) {
    final version = _store.recordingVersion;
    final earlier = toy.recordings.where((v) => v != version).length;
    final recording = owner && version != null && toy.recording?.$1 == version;
    final agreed = owner ? toy.check : null;
    final checkLapse = agreed == null
        ? null
        : agreed.$1 != _store.checkVersion
        ? 'text_changed'
        : agreed.$2 != _store.providerId
        ? 'provider_changed'
        : null;
    final check = agreed != null && checkLapse == null;
    final recordingLapse = owner && toy.recording != null && !recording
        ? 'text_changed'
        : null;
    String state(bool given, String? lapse) => given
        ? 'given'
        : lapse != null
        ? 'lapsed'
        : 'none';
    final chosen = toy.chosen;
    return DeviceWakeWord.fromJson({
      'phrase': _store.phrase,
      'language': _store.phrase == null ? null : 'zh-CN',
      'sensitivity': chosen ?? _store.defaultSensitivity,
      'chosen': chosen,
      'default': _store.defaultSensitivity,
      'applied_to_device': _store.applied,
      'recording': {
        'available': version != null,
        'version': version,
        'granted': recording,
        'granted_at': recording ? '2026-01-01T00:00:00Z' : null,
        'state': state(recording, recordingLapse),
        'lapsed_reason': recordingLapse,
        'retention_days': _store.retentionDays,
        'count': owner ? toy.recordings.length : 0,
        'earlier_count': owner ? earlier : 0,
        'earlier_covered': recording && (toy.recording?.$2 ?? false),
      },
      'second_check': {
        'available':
            _store.checkVersion != null &&
            _store.productCheck &&
            _store.providerId != null,
        'version': _store.checkVersion,
        'granted': check,
        'granted_at': check ? '2026-01-01T00:00:00Z' : null,
        'state': state(check, checkLapse),
        'lapsed_reason': checkLapse,
        'provider_id': _store.providerId,
        'purpose': 'wake_word_check',
        'sent_to': 'speech_provider',
        'provider_name': _store.providerName,
        'kept_by_platform': false,
      },
    });
  }

  @override
  Future<DeviceWakeWord> get(String deviceId) =>
      _call(deviceId, (_, toy, owner) => _view(toy, owner), ownerOnly: false);

  @override
  Future<DeviceWakeWord> setSensitivity(String deviceId, String? level) =>
      _call(deviceId, (_, toy, owner) {
        toy.chosen = level;
        return _view(toy, owner);
      });

  @override
  Future<DeviceWakeWord> grant(
    String deviceId,
    WakeConsentKind kind, {
    required String version,
    String? provider,
    bool includeEarlier = false,
  }) => _call(deviceId, (_, toy, owner) {
    switch (kind) {
      case WakeConsentKind.check:
        if (_store.checkVersion == null ||
            !_store.productCheck ||
            _store.providerId == null) {
          throw ApiException.known(ErrorCode.wakeCheckUnavailable, 409);
        }
        if (version != _store.checkVersion) {
          throw ApiException.known(ErrorCode.wakeCheckConsentOutdated, 409);
        }
        if (provider != _store.providerId) {
          throw ApiException.known(ErrorCode.wakeCheckProviderChanged, 409);
        }
        toy.check = (version, provider);
      case WakeConsentKind.recording:
        if (_store.recordingVersion == null) {
          throw ApiException.known(ErrorCode.wakeRecordingUnavailable, 409);
        }
        if (version != _store.recordingVersion) {
          throw ApiException.known(ErrorCode.wakeRecordingConsentOutdated, 409);
        }
        toy.recording = (version, includeEarlier);
    }
    return _view(toy, owner);
  });

  @override
  Future<void> revoke(String deviceId, WakeConsentKind kind) =>
      _call(deviceId, (_, toy, _) {
        switch (kind) {
          case WakeConsentKind.check:
            toy.check = null;
          case WakeConsentKind.recording:
            toy.recording = null;
            toy.recordings.clear();
        }
      });
}
