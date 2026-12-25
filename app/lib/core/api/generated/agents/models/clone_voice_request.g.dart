// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'clone_voice_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CloneVoiceRequest _$CloneVoiceRequestFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['audio', 'name', 'language', 'consent'],
    disallowNullValues: const ['audio', 'name', 'language', 'consent'],
  );
  return CloneVoiceRequest(
    audio: json['audio'] as String,
    name: json['name'] as String,
    language: json['language'] as String,
    consent: json['consent'] as bool,
    additionalProperties:
        CloneVoiceRequest._extras(json, 'additionalProperties') == null
        ? const {}
        : CloneVoiceRequest._readExtras(
            CloneVoiceRequest._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$CloneVoiceRequestToJson(CloneVoiceRequest instance) =>
    <String, dynamic>{
      'audio': instance.audio,
      'name': instance.name,
      'language': instance.language,
      'consent': instance.consent,
    };
