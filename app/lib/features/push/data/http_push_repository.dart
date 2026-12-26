import '../../../core/api/api.dart';
import '../../../core/api/http_call.dart';
import '../domain/push_repository.dart';

class HttpPushRepository implements PushRepository {
  HttpPushRepository(AppApi api) : _push = api.push;

  final PushClient _push;

  @override
  Future<void> register(
    String installationId,
    PushPhoneRegistration$Request phone,
  ) => httpCall(
    () => _push.registerPushPhone(installationId: installationId, body: phone),
  );

  @override
  Future<void> unregister(String installationId) =>
      httpCall(() => _push.removePushPhone(installationId: installationId));

  @override
  Future<PushPreferences> preferences() => httpCall(_push.getPushPreferences);

  @override
  Future<PushPreferences> update(PushPreferencesUpdate update) =>
      httpCall(() => _push.updatePushPreferences(body: update));

  @override
  Future<void> setMuted(String deviceId, {required bool muted}) => httpCall(
    () => muted
        ? _push.muteDevicePush(deviceId: deviceId)
        : _push.unmuteDevicePush(deviceId: deviceId),
  );
}
