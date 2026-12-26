import 'package:flutter/foundation.dart';

/// Where a push leads. The data of a push is untrusted: anything unexpected
/// makes it lead nowhere.
@immutable
class PushTarget {
  const PushTarget({required this.kind, this.alarmId, this.deviceId});

  static const kinds = {
    'alarm',
    'alarm_repeat',
    'alarm_group',
    'alarm_summary',
  };

  /// Ids go into paths: no separators, no dots.
  static final _id = RegExp(r'^[A-Za-z0-9_-]{1,64}$');

  static PushTarget? parse(Map<String, Object?> data) {
    final kind = data['kind'];
    if (kind is! String || !kinds.contains(kind)) return null;
    String? alarm;
    String? device;
    for (final key in ['alarm_id', 'device_id']) {
      final value = data[key];
      if (value == null || value == '') continue;
      if (value is! String || !_id.hasMatch(value)) return null;
      key == 'alarm_id' ? alarm = value : device = value;
    }
    return PushTarget(kind: kind, alarmId: alarm, deviceId: device);
  }

  final String kind;
  final String? alarmId;
  final String? deviceId;
}
