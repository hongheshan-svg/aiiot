// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'thing_property.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ThingProperty _$ThingPropertyFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['id', 'name', 'type', 'access'],
    disallowNullValues: const ['id', 'name', 'type', 'access'],
  );
  return ThingProperty(
    id: json['id'] as String,
    name: json['name'] as String,
    type: ThingProperty._read_type(json['type']),
    access: ThingProperty._read_access(json['access']),
    min: json['min'] as num?,
    max: json['max'] as num?,
    step: json['step'] as num?,
    unit: json['unit'] as String?,
    options: (json['options'] as List<dynamic>?)
        ?.map((e) => ThingPropertyOption.fromJson(e as Map<String, dynamic>))
        .toList(),
    widget: json['widget'] as String?,
    confirm: json['confirm'] as bool?,
    additionalProperties:
        ThingProperty._extras(json, 'additionalProperties') == null
        ? const {}
        : ThingProperty._readExtras(
            ThingProperty._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$ThingPropertyToJson(ThingProperty instance) =>
    <String, dynamic>{
      'id': instance.id,
      'name': instance.name,
      'type': ?ThingProperty._write_type(instance.type),
      'access': ?ThingProperty._write_access(instance.access),
      'min': ?instance.min,
      'max': ?instance.max,
      'step': ?instance.step,
      'unit': ?instance.unit,
      'options': ?instance.options?.map((e) => e.toJson()).toList(),
      'widget': ?instance.widget,
      'confirm': ?instance.confirm,
    };
