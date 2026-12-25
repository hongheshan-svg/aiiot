// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'device_shadow.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

DeviceShadow _$DeviceShadowFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['reported', 'desired', 'version', 'updated_at'],
    disallowNullValues: const ['reported', 'desired', 'version', 'updated_at'],
  );
  return DeviceShadow(
    reported: json['reported'] as Map<String, dynamic>,
    desired: json['desired'] as Map<String, dynamic>,
    failed: (json['failed'] as Map<String, dynamic>?)?.map(
      (k, e) =>
          MapEntry(k, PropertyFailure.fromJson(e as Map<String, dynamic>)),
    ),
    version: DeviceShadow._read_version(json['version']),
    updatedAt: DeviceShadow._read_updatedAt(json['updated_at']),
    additionalProperties:
        DeviceShadow._extras(json, 'additionalProperties') == null
        ? const {}
        : DeviceShadow._readExtras(
            DeviceShadow._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$DeviceShadowToJson(DeviceShadow instance) =>
    <String, dynamic>{
      'reported': instance.reported,
      'desired': instance.desired,
      'failed': ?instance.failed?.map((k, e) => MapEntry(k, e.toJson())),
      'version': ?DeviceShadow._write_version(instance.version),
      'updated_at': ?DeviceShadow._write_updatedAt(instance.updatedAt),
    };
