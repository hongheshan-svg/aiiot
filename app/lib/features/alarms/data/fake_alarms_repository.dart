import '../../../core/api/api.dart';
import '../../../core/fake/fake_client.dart';
import '../../../core/fake/fake_devices.dart';
import '../domain/alarms_repository.dart';

class FakeAlarmsRepository implements AlarmsRepository {
  const FakeAlarmsRepository(this._client, {this.language = 'zh'});

  final FakeClient _client;
  final String language;

  @override
  Future<PageResult<Alarm>> list({
    required bool active,
    String? deviceId,
    String? cursor,
  }) => _client.call((backend, account) {
    backend.language = language;
    if (deviceId != null) account.device(deviceId);
    return backend.page([
      for (final alarm in backend.alarmsOf(account, deviceId))
        if (alarm.active == active) alarm,
    ], cursor: cursor);
  });

  @override
  Future<Alarm> acknowledge(String id) => _client.call((backend, account) {
    backend.language = language;
    final at = account.alarms.indexWhere((alarm) => alarm.id == id);
    if (at < 0) throw ApiException.known(ErrorCode.alarmNotFound, 404);
    var alarm = account.alarms[at];
    final role = account.device(alarm.deviceId).detail.bindingRole;
    if (role != BindingRole.owner) {
      throw ApiException.known(ErrorCode.deviceOwnerRequired, 403);
    }
    // The first acknowledgement stays.
    if (alarm.acknowledgedAt == null) {
      alarm = account.alarms[at] = alarm.copyWith(
        acknowledgedAt: backend.now().toUtc(),
        acknowledgedBy: AlarmAcknowledgedBy.user,
      );
    }
    return backend.localizedAlarm(alarm);
  });
}
