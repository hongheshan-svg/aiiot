// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'thing_property_option.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ThingPropertyOption _$ThingPropertyOptionFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['value', 'name'],
    disallowNullValues: const ['value', 'name'],
  );
  return ThingPropertyOption(
    value: json['value'] as String,
    name: json['name'] as String,
    additionalProperties:
        ThingPropertyOption._extras(json, 'additionalProperties') == null
        ? const {}
        : ThingPropertyOption._readExtras(
            ThingPropertyOption._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$ThingPropertyOptionToJson(
  ThingPropertyOption instance,
) => <String, dynamic>{'value': instance.value, 'name': instance.name};
