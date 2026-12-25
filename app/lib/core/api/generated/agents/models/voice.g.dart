// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'voice.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Voice _$VoiceFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const [
      'id',
      'name',
      'gender',
      'language',
      'tags',
      'kind',
      'status',
    ],
    disallowNullValues: const [
      'id',
      'name',
      'gender',
      'language',
      'tags',
      'kind',
      'status',
    ],
  );
  return Voice(
    id: Voice._read_id(json['id']),
    name: json['name'] as String,
    gender: Voice._read_gender(json['gender']),
    language: json['language'] as String,
    sampleUrl: json['sample_url'] as String?,
    tags: (json['tags'] as List<dynamic>).map((e) => e as String).toList(),
    kind: Voice._read_kind(json['kind']),
    status: Voice._read_status(json['status']),
    failureCode: Voice._read_failureCode(json['failure_code']),
    consentedAt: Voice._read_consentedAt(json['consented_at']),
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
  'kind': ?Voice._write_kind(instance.kind),
  'status': ?Voice._write_status(instance.status),
  'failure_code': ?Voice._write_failureCode(instance.failureCode),
  'consented_at': ?Voice._write_consentedAt(instance.consentedAt),
};
