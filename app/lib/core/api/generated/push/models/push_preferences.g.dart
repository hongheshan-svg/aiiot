// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'push_preferences.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PushPreferences _$PushPreferencesFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'enabled',
      'min_severity',
      'quiet_hours',
      'timezone',
      'muted_device_ids',
    ],
    requiredKeys: const [
      'enabled',
      'min_severity',
      'quiet_hours',
      'timezone',
      'muted_device_ids',
    ],
    disallowNullValues: const [
      'enabled',
      'min_severity',
      'quiet_hours',
      'muted_device_ids',
    ],
  );
  return PushPreferences(
    enabled: json['enabled'] as bool,
    minSeverity: PushPreferences._read_minSeverity(json['min_severity']),
    quietHours: QuietHours.fromJson(
      json['quiet_hours'] as Map<String, dynamic>,
    ),
    timezone: json['timezone'] as String?,
    mutedDeviceIds: PushPreferences._read_mutedDeviceIds(
      json['muted_device_ids'],
    ),
  );
}

Map<String, dynamic> _$PushPreferencesToJson(PushPreferences instance) =>
    <String, dynamic>{
      'enabled': instance.enabled,
      'min_severity': ?PushPreferences._write_minSeverity(instance.minSeverity),
      'quiet_hours': instance.quietHours.toJson(),
      'timezone': instance.timezone,
      'muted_device_ids': ?PushPreferences._write_mutedDeviceIds(
        instance.mutedDeviceIds,
      ),
    };
