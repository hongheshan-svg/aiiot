import '../../../core/api/api.dart';
import '../../../core/fake/fake_client.dart';
import '../../../core/push/push_models.dart';
import '../domain/push_repository.dart';

class FakePushRepository implements PushRepository {
  const FakePushRepository(this._client);

  final FakeClient _client;

  static final _installation = RegExp(r'^[A-Za-z0-9._-]{8,64}$');
  static final _time = RegExp(r'^([01]\d|2[0-3]):[0-5]\d$');

  static Never _invalid() =>
      throw ApiException.known(ErrorCode.requestValidationFailed, 422);

  @override
  Future<void> register(String installationId, PushPhone phone) =>
      _client.call((backend, account) {
        if (!_installation.hasMatch(installationId) || phone.token.isEmpty) {
          _invalid();
        }
        // The same phone or token under another account moves to this one.
        backend.phones.removeWhere(
          (_, other) => other.phone.token == phone.token,
        );
        backend.phones[installationId] = (user: account.user.id, phone: phone);
      });

  @override
  Future<void> unregister(String installationId) =>
      _client.call((backend, account) {
        if (backend.phones[installationId]?.user == account.user.id) {
          backend.phones.remove(installationId);
        }
      });

  @override
  Future<PushPreferences> preferences() =>
      _client.call((backend, account) => account.push);

  @override
  Future<PushPreferences> update(PushPreferencesPatch patch) =>
      _client.call((backend, account) {
        final severity = patch.minSeverity;
        if (severity != null && !pushSeverities.contains(severity)) _invalid();
        for (final time in [patch.quietStart, patch.quietEnd]) {
          if (time != null && !_time.hasMatch(time)) _invalid();
        }
        return account.push = account.push.copyWith(
          enabled: patch.enabled,
          minSeverity: severity,
          quietEnabled: patch.quietEnabled,
          quietStart: patch.quietStart,
          quietEnd: patch.quietEnd,
          timezone: patch.timezone == null
              ? null
              : () => patch.timezone!.isEmpty ? null : patch.timezone,
        );
      });

  @override
  Future<void> setMuted(String deviceId, {required bool muted}) =>
      _client.call((backend, account) {
        account.device(deviceId);
        account.push = account.push.copyWith(
          mutedDeviceIds: [
            for (final id in account.push.mutedDeviceIds)
              if (id != deviceId) id,
            if (muted) deviceId,
          ],
        );
      });
}
