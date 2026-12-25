// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'display_section.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

DisplaySection _$DisplaySectionFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['title', 'properties', 'services', 'trend'],
    disallowNullValues: const ['title', 'properties', 'services', 'trend'],
  );
  return DisplaySection(
    title: json['title'] as String,
    properties: (json['properties'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    services: (json['services'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    trend: json['trend'] as bool,
    additionalProperties:
        DisplaySection._extras(json, 'additionalProperties') == null
        ? const {}
        : DisplaySection._readExtras(
            DisplaySection._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$DisplaySectionToJson(DisplaySection instance) =>
    <String, dynamic>{
      'title': instance.title,
      'properties': instance.properties,
      'services': instance.services,
      'trend': instance.trend,
    };
