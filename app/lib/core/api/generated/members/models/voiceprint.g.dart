// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'voiceprint.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Voiceprint _$VoiceprintFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['state'],
    disallowNullValues: const ['state'],
  );
  return Voiceprint(
    state: Voiceprint._read_state(json['state']),
    consentedAt: Voiceprint._read_consentedAt(json['consented_at']),
    additionalProperties:
        Voiceprint._extras(json, 'additionalProperties') == null
        ? const {}
        : Voiceprint._readExtras(
            Voiceprint._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$VoiceprintToJson(Voiceprint instance) =>
    <String, dynamic>{
      'state': ?Voiceprint._write_state(instance.state),
      'consented_at': ?Voiceprint._write_consentedAt(instance.consentedAt),
    };
