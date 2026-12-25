import '../../../core/api/api.dart';

/// Alarms of the user's devices. Every method throws [ApiException].
abstract interface class AlarmsRepository {
  /// Newest first: those of [deviceId] and of the devices behind it, or of all
  /// devices. [active] picks those going on or the past ones.
  Future<PageResult<Alarm>> list({
    required bool active,
    String? deviceId,
    String? cursor,
  });

  /// Owner only.
  Future<Alarm> acknowledge(String id);
}
