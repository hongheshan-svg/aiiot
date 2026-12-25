// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'device_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

DevicePage _$DevicePageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['items', 'next_cursor'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return DevicePage(
    items: (json['items'] as List<dynamic>)
        .map((e) => Device.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: DevicePage._read_nextCursor(json['next_cursor']),
    additionalProperties:
        DevicePage._extras(json, 'additionalProperties') == null
        ? const {}
        : DevicePage._readExtras(
            DevicePage._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$DevicePageToJson(DevicePage instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': ?DevicePage._write_nextCursor(instance.nextCursor),
    };
