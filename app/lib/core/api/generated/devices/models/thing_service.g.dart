// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'thing_service.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ThingService _$ThingServiceFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const [
      'id',
      'name',
      'named',
      'input_schema',
      'widget',
      'confirm',
    ],
    disallowNullValues: const [
      'id',
      'name',
      'named',
      'input_schema',
      'widget',
      'confirm',
    ],
  );
  return ThingService(
    id: json['id'] as String,
    name: json['name'] as String,
    named: json['named'] as bool,
    description: json['description'] as String?,
    inputSchema: json['input_schema'] as Map<String, dynamic>,
    widget: json['widget'] as String,
    confirm: json['confirm'] as bool,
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
      'named': instance.named,
      'description': ?instance.description,
      'input_schema': instance.inputSchema,
      'widget': instance.widget,
      'confirm': instance.confirm,
    };
