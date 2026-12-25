// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'latest_value.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

LatestValue _$LatestValueFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['property', 'value', 'at', 'quality'],
    disallowNullValues: const ['property', 'at', 'quality'],
  );
  return LatestValue(
    property: json['property'] as String,
    value: json['value'],
    at: LatestValue._read_at(json['at']),
    quality: json['quality'] as String,
    additionalProperties:
        LatestValue._extras(json, 'additionalProperties') == null
        ? const {}
        : LatestValue._readExtras(
            LatestValue._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$LatestValueToJson(LatestValue instance) =>
    <String, dynamic>{
      'property': instance.property,
      'value': instance.value,
      'at': ?LatestValue._write_at(instance.at),
      'quality': instance.quality,
    };
