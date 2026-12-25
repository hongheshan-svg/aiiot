// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'property_failure.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PropertyFailure _$PropertyFailureFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['code', 'at'],
    disallowNullValues: const ['code', 'at'],
  );
  return PropertyFailure(
    code: json['code'] as String,
    at: PropertyFailure._read_at(json['at']),
    additionalProperties:
        PropertyFailure._extras(json, 'additionalProperties') == null
        ? const {}
        : PropertyFailure._readExtras(
            PropertyFailure._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$PropertyFailureToJson(PropertyFailure instance) =>
    <String, dynamic>{
      'code': instance.code,
      'at': ?PropertyFailure._write_at(instance.at),
    };
