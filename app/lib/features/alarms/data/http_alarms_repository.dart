import '../../../core/api/api.dart';
import '../../../core/api/http_call.dart';
import '../domain/alarms_repository.dart';

class HttpAlarmsRepository implements AlarmsRepository {
  HttpAlarmsRepository(AppApi api) : _alarms = api.alarms;

  final AlarmsClient _alarms;

  @override
  Future<PageResult<Alarm>> list({
    required bool active,
    String? deviceId,
    String? cursor,
  }) => httpCall(() async {
    final page = deviceId == null
        ? await _alarms.listAlarms(active: active, cursor: cursor)
        : await _alarms.listDeviceAlarms(
            deviceId: deviceId,
            active: active,
            cursor: cursor,
          );
    return PageResult(page.items, nextCursor: page.nextCursor);
  });

  @override
  Future<Alarm> acknowledge(String id) =>
      httpCall(() => _alarms.acknowledgeAlarm(alarmId: id));
}
