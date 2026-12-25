// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'enrol_voiceprint_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

EnrolVoiceprintRequest _$EnrolVoiceprintRequestFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    requiredKeys: const ['recordings', 'consent'],
    disallowNullValues: const ['recordings', 'consent'],
  );
  return EnrolVoiceprintRequest(
    recordings: (json['recordings'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    consent: json['consent'] as bool,
    additionalProperties:
        EnrolVoiceprintRequest._extras(json, 'additionalProperties') == null
        ? const {}
        : EnrolVoiceprintRequest._readExtras(
            EnrolVoiceprintRequest._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$EnrolVoiceprintRequestToJson(
  EnrolVoiceprintRequest instance,
) => <String, dynamic>{
  'recordings': instance.recordings,
  'consent': instance.consent,
};
