// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wake_consent_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WakeConsentRequest _$WakeConsentRequestFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['version'],
    requiredKeys: const ['version'],
    disallowNullValues: const ['version'],
  );
  return WakeConsentRequest(version: json['version'] as String);
}

Map<String, dynamic> _$WakeConsentRequestToJson(WakeConsentRequest instance) =>
    <String, dynamic>{'version': instance.version};
