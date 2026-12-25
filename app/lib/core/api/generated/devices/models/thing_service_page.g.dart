// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'thing_service_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ThingServicePage _$ThingServicePageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['items', 'next_cursor'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return ThingServicePage(
    items: (json['items'] as List<dynamic>)
        .map((e) => ThingService.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: ThingServicePage._read_nextCursor(json['next_cursor']),
    additionalProperties:
        ThingServicePage._extras(json, 'additionalProperties') == null
        ? const {}
        : ThingServicePage._readExtras(
            ThingServicePage._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$ThingServicePageToJson(ThingServicePage instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': ?ThingServicePage._write_nextCursor(instance.nextCursor),
    };
