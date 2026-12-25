// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'voice.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Voice _$VoiceFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['id', 'name', 'gender', 'language', 'tags'],
    disallowNullValues: const ['id', 'name', 'gender', 'language', 'tags'],
  );
  return Voice(
    id: Voice._read_id(json['id']),
    name: json['name'] as String,
    gender: Voice._read_gender(json['gender']),
    language: json['language'] as String,
    sampleUrl: json['sample_url'] as String?,
    tags: (json['tags'] as List<dynamic>).map((e) => e as String).toList(),
    additionalProperties: Voice._extras(json, 'additionalProperties') == null
        ? const {}
        : Voice._readExtras(Voice._extras(json, 'additionalProperties')),
  );
}

Map<String, dynamic> _$VoiceToJson(Voice instance) => <String, dynamic>{
  'id': ?Voice._write_id(instance.id),
  'name': instance.name,
  'gender': ?Voice._write_gender(instance.gender),
  'language': instance.language,
  'sample_url': ?instance.sampleUrl,
  'tags': instance.tags,
};
