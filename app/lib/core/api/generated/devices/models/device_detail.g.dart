// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'device_detail.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

DeviceDetail _$DeviceDetailFromJson(Map<String, dynamic> json) {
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
      'properties',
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
      'properties',
    ],
  );
  return DeviceDetail(
    id: DeviceDetail._read_id(json['id']),
    name: json['name'] as String,
    status: DeviceDetail._read_status(json['status']),
    online: json['online'] as bool,
    lastSeenAt: DeviceDetail._read_lastSeenAt(json['last_seen_at']),
    bindingRole: DeviceDetail._read_bindingRole(json['binding_role']),
    product: ProductSummary.fromJson(json['product'] as Map<String, dynamic>),
    agent: json['agent'] == null
        ? null
        : AgentSummary.fromJson(json['agent'] as Map<String, dynamic>),
    voiceLock: DeviceDetail._read_voiceLock(json['voice_lock']),
    deviceKey: json['device_key'] as String?,
    serialNumber: json['serial_number'] as String?,
    firmwareVersion: json['firmware_version'] as String?,
    boardType: json['board_type'] as String?,
    activatedAt: DeviceDetail._read_activatedAt(json['activated_at']),
    createdAt: DeviceDetail._read_createdAt(json['created_at']),
    properties: (json['properties'] as List<dynamic>)
        .map((e) => ThingProperty.fromJson(e as Map<String, dynamic>))
        .toList(),
    additionalProperties:
        DeviceDetail._extras(json, 'additionalProperties') == null
        ? const {}
        : DeviceDetail._readExtras(
            DeviceDetail._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$DeviceDetailToJson(DeviceDetail instance) =>
    <String, dynamic>{
      'id': ?DeviceDetail._write_id(instance.id),
      'name': instance.name,
      'status': ?DeviceDetail._write_status(instance.status),
      'online': instance.online,
      'last_seen_at': ?DeviceDetail._write_lastSeenAt(instance.lastSeenAt),
      'binding_role': ?DeviceDetail._write_bindingRole(instance.bindingRole),
      'product': instance.product.toJson(),
      'agent': ?instance.agent?.toJson(),
      'voice_lock': ?DeviceDetail._write_voiceLock(instance.voiceLock),
      'device_key': ?instance.deviceKey,
      'serial_number': ?instance.serialNumber,
      'firmware_version': ?instance.firmwareVersion,
      'board_type': ?instance.boardType,
      'activated_at': ?DeviceDetail._write_activatedAt(instance.activatedAt),
      'created_at': ?DeviceDetail._write_createdAt(instance.createdAt),
      'properties': instance.properties.map((e) => e.toJson()).toList(),
    };
