// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'push_preferences_update.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PushPreferencesUpdate _$PushPreferencesUpdateFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['enabled', 'min_severity', 'quiet_hours', 'timezone'],
  );
  return PushPreferencesUpdate(
    enabled: json['enabled'] as bool?,
    minSeverity: PushPreferencesUpdate._read_minSeverity(json['min_severity']),
    quietHours: json['quiet_hours'] == null
        ? null
        : PushPreferencesUpdateQuietHours.fromJson(
            json['quiet_hours'] as Map<String, dynamic>,
          ),
    timezone: json['timezone'] as String?,
  );
}

Map<String, dynamic> _$PushPreferencesUpdateToJson(
  PushPreferencesUpdate instance,
) => <String, dynamic>{
  'enabled': ?instance.enabled,
  'min_severity': ?PushPreferencesUpdate._write_minSeverity(
    instance.minSeverity,
  ),
  'quiet_hours': ?instance.quietHours?.toJson(),
  'timezone': ?instance.timezone,
};
