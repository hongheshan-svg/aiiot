// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'alarm_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AlarmPage _$AlarmPageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['items', 'next_cursor'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return AlarmPage(
    items: (json['items'] as List<dynamic>)
        .map((e) => Alarm.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: AlarmPage._read_nextCursor(json['next_cursor']),
    additionalProperties:
        AlarmPage._extras(json, 'additionalProperties') == null
        ? const {}
        : AlarmPage._readExtras(
            AlarmPage._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$AlarmPageToJson(AlarmPage instance) => <String, dynamic>{
  'items': instance.items.map((e) => e.toJson()).toList(),
  'next_cursor': ?AlarmPage._write_nextCursor(instance.nextCursor),
};
