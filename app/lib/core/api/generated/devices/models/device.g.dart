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
};
