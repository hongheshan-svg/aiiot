// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wake_recording_consent_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WakeRecordingConsentRequest _$WakeRecordingConsentRequestFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['version', 'include_earlier'],
    requiredKeys: const ['version'],
    disallowNullValues: const ['version'],
  );
  return WakeRecordingConsentRequest(
    version: json['version'] as String,
    includeEarlier:
        WakeRecordingConsentRequest._presentValue(json, 'include_earlier') ==
            null
        ? false
        : WakeRecordingConsentRequest._read_includeEarlier(
            WakeRecordingConsentRequest._presentValue(json, 'include_earlier')
                as Object,
          ),
  );
}

Map<String, dynamic> _$WakeRecordingConsentRequestToJson(
  WakeRecordingConsentRequest instance,
) => <String, dynamic>{
  'version': instance.version,
  'include_earlier': WakeRecordingConsentRequest._write_includeEarlier(
    instance.includeEarlier,
  ),
};
