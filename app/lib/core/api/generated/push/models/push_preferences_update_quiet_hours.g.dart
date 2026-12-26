// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'push_preferences_update_quiet_hours.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PushPreferencesUpdateQuietHours _$PushPreferencesUpdateQuietHoursFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(json, allowedKeys: const ['enabled', 'start', 'end']);
  return PushPreferencesUpdateQuietHours(
    enabled: json['enabled'] as bool?,
    start: json['start'] as String?,
    end: json['end'] as String?,
  );
}

Map<String, dynamic> _$PushPreferencesUpdateQuietHoursToJson(
  PushPreferencesUpdateQuietHours instance,
) => <String, dynamic>{
  'enabled': ?instance.enabled,
  'start': ?instance.start,
  'end': ?instance.end,
};
