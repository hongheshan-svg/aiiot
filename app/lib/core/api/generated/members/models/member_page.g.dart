// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'member_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

MemberPage _$MemberPageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['items', 'next_cursor'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return MemberPage(
    items: (json['items'] as List<dynamic>)
        .map((e) => Member.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: MemberPage._read_nextCursor(json['next_cursor']),
    additionalProperties:
        MemberPage._extras(json, 'additionalProperties') == null
        ? const {}
        : MemberPage._readExtras(
            MemberPage._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$MemberPageToJson(MemberPage instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': ?MemberPage._write_nextCursor(instance.nextCursor),
    };
