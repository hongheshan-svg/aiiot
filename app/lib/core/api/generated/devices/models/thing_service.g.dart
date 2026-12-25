// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'thing_service.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ThingService _$ThingServiceFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['id', 'name', 'input_schema'],
    disallowNullValues: const ['id', 'name', 'input_schema'],
  );
  return ThingService(
    id: json['id'] as String,
    name: json['name'] as String,
    description: json['description'] as String?,
    inputSchema: json['input_schema'] as Map<String, dynamic>,
    additionalProperties:
        ThingService._extras(json, 'additionalProperties') == null
        ? const {}
        : ThingService._readExtras(
            ThingService._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$ThingServiceToJson(ThingService instance) =>
    <String, dynamic>{
      'id': instance.id,
      'name': instance.name,
      'description': ?instance.description,
      'input_schema': instance.inputSchema,
    };
