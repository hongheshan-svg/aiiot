// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'region.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Region _$RegionFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['code', 'name', 'api_base_url'],
    disallowNullValues: const ['code', 'name', 'api_base_url'],
  );
  return Region(
    code: json['code'] as String,
    name: json['name'] as String,
    apiBaseUrl: json['api_base_url'] as String,
    additionalProperties: Region._extras(json, 'additionalProperties') == null
        ? const {}
        : Region._readExtras(Region._extras(json, 'additionalProperties')),
  );
}

Map<String, dynamic> _$RegionToJson(Region instance) => <String, dynamic>{
  'code': instance.code,
  'name': instance.name,
  'api_base_url': instance.apiBaseUrl,
};
