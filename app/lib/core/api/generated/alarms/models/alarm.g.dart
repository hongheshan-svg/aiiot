// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'alarm.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Alarm _$AlarmFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const [
      'id',
      'device_id',
      'device_name',
      'property',
      'property_name',
      'unit',
      'severity',
      'active',
      'value',
      'comparison',
      'threshold',
      'first_at',
      'last_at',
      'cleared_at',
      'acknowledged_at',
      'acknowledged_by',
    ],
    disallowNullValues: const [
      'id',
      'device_id',
      'device_name',
      'property',
      'property_name',
      'severity',
      'active',
      'value',
      'first_at',
      'last_at',
    ],
  );
  return Alarm(
    id: Alarm._read_id(json['id']),
    deviceId: Alarm._read_deviceId(json['device_id']),
    deviceName: json['device_name'] as String,
    property: json['property'] as String,
    propertyName: json['property_name'] as String,
    unit: json['unit'] as String?,
    severity: Alarm._read_severity(json['severity']),
    active: json['active'] as bool,
    value: json['value'] as num,
    comparison: json['comparison'] as String?,
    threshold: json['threshold'] as num?,
    firstAt: Alarm._read_firstAt(json['first_at']),
    lastAt: Alarm._read_lastAt(json['last_at']),
    clearedAt: Alarm._read_clearedAt(json['cleared_at']),
    acknowledgedAt: Alarm._read_acknowledgedAt(json['acknowledged_at']),
    acknowledgedBy: Alarm._read_acknowledgedBy(json['acknowledged_by']),
    additionalProperties: Alarm._extras(json, 'additionalProperties') == null
        ? const {}
        : Alarm._readExtras(Alarm._extras(json, 'additionalProperties')),
  );
}

Map<String, dynamic> _$AlarmToJson(Alarm instance) => <String, dynamic>{
  'id': ?Alarm._write_id(instance.id),
  'device_id': ?Alarm._write_deviceId(instance.deviceId),
  'device_name': instance.deviceName,
  'property': instance.property,
  'property_name': instance.propertyName,
  'unit': instance.unit,
  'severity': ?Alarm._write_severity(instance.severity),
  'active': instance.active,
  'value': instance.value,
  'comparison': instance.comparison,
  'threshold': instance.threshold,
  'first_at': ?Alarm._write_firstAt(instance.firstAt),
  'last_at': ?Alarm._write_lastAt(instance.lastAt),
  'cleared_at': Alarm._write_clearedAt(instance.clearedAt),
  'acknowledged_at': Alarm._write_acknowledgedAt(instance.acknowledgedAt),
  'acknowledged_by': Alarm._write_acknowledgedBy(instance.acknowledgedBy),
};
