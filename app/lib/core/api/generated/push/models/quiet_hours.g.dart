// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'quiet_hours.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

QuietHours _$QuietHoursFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['enabled', 'start', 'end'],
    requiredKeys: const ['enabled', 'start', 'end'],
    disallowNullValues: const ['enabled', 'start', 'end'],
  );
  return QuietHours(
    enabled: json['enabled'] as bool,
    start: json['start'] as String,
    end: json['end'] as String,
  );
}

Map<String, dynamic> _$QuietHoursToJson(QuietHours instance) =>
    <String, dynamic>{
      'enabled': instance.enabled,
      'start': instance.start,
      'end': instance.end,
    };
