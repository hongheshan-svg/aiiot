// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'device.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Device _$DeviceFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const [
      'id',
      'name',
      'status',
      'online',
      'binding_role',
      'product',
      'voice_lock',
      'created_at',
      'child_count',
      'display',
      'values',
      'active_alarms',
    ],
    disallowNullValues: const [
      'id',
      'name',
      'status',
      'online',
      'binding_role',
      'product',
      'voice_lock',
      'created_at',
      'child_count',
      'display',
      'values',
      'active_alarms',
    ],
  );
  return Device(
    id: Device._read_id(json['id']),
    name: json['name'] as String,
    status: Device._read_status(json['status']),
    online: json['online'] as bool,
    lastSeenAt: Device._read_lastSeenAt(json['last_seen_at']),
    bindingRole: Device._read_bindingRole(json['binding_role']),
    product: ProductSummary.fromJson(json['product'] as Map<String, dynamic>),
    agent: json['agent'] == null
        ? null
        : AgentSummary.fromJson(json['agent'] as Map<String, dynamic>),
    voiceLock: Device._read_voiceLock(json['voice_lock']),
    deviceKey: json['device_key'] as String?,
    serialNumber: json['serial_number'] as String?,
    firmwareVersion: json['firmware_version'] as String?,
    boardType: json['board_type'] as String?,
    activatedAt: Device._read_activatedAt(json['activated_at']),
    createdAt: Device._read_createdAt(json['created_at']),
    parentId: json['parent_id'] as String?,
    address: json['address'] as String?,
    childCount: Device._read_childCount(json['child_count']),
    display: ProductDisplay.fromJson(json['display'] as Map<String, dynamic>),
    values: (json['values'] as List<dynamic>)
        .map((e) => LatestValue.fromJson(e as Map<String, dynamic>))
        .toList(),
    activeAlarms: Device._read_activeAlarms(json['active_alarms']),
    alarmSeverity: Device._read_alarmSeverity(json['alarm_severity']),
    additionalProperties: Device._extras(json, 'additionalProperties') == null
        ? const {}
        : Device._readExtras(Device._extras(json, 'additionalProperties')),
  );
}

Map<String, dynamic> _$DeviceToJson(Device instance) => <String, dynamic>{
  'id': ?Device._write_id(instance.id),
  'name': instance.name,
  'status': ?Device._write_status(instance.status),
  'online': instance.online,
  'last_seen_at': ?Device._write_lastSeenAt(instance.lastSeenAt),
  'binding_role': ?Device._write_bindingRole(instance.bindingRole),
  'product': instance.product.toJson(),
  'agent': ?instance.agent?.toJson(),
  'voice_lock': ?Device._write_voiceLock(instance.voiceLock),
  'device_key': ?instance.deviceKey,
  'serial_number': ?instance.serialNumber,
  'firmware_version': ?instance.firmwareVersion,
  'board_type': ?instance.boardType,
  'activated_at': ?Device._write_activatedAt(instance.activatedAt),
  'created_at': ?Device._write_createdAt(instance.createdAt),
  'parent_id': ?instance.parentId,
  'address': ?instance.address,
  'child_count': ?Device._write_childCount(instance.childCount),
  'display': instance.display.toJson(),
  'values': instance.values.map((e) => e.toJson()).toList(),
  'active_alarms': ?Device._write_activeAlarms(instance.activeAlarms),
  'alarm_severity': ?Device._write_alarmSeverity(instance.alarmSeverity),
};
