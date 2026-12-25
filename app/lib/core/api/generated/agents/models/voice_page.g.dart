// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'voice_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

VoicePage _$VoicePageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['items', 'next_cursor'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return VoicePage(
    items: (json['items'] as List<dynamic>)
        .map((e) => Voice.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: VoicePage._read_nextCursor(json['next_cursor']),
    additionalProperties:
        VoicePage._extras(json, 'additionalProperties') == null
        ? const {}
        : VoicePage._readExtras(
            VoicePage._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$VoicePageToJson(VoicePage instance) => <String, dynamic>{
  'items': instance.items.map((e) => e.toJson()).toList(),
  'next_cursor': ?VoicePage._write_nextCursor(instance.nextCursor),
};
