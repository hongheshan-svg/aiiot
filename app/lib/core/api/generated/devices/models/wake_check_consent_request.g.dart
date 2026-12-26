// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wake_check_consent_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WakeCheckConsentRequest _$WakeCheckConsentRequestFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['version', 'provider'],
    requiredKeys: const ['version', 'provider'],
    disallowNullValues: const ['version', 'provider'],
  );
  return WakeCheckConsentRequest(
    version: json['version'] as String,
    provider: json['provider'] as String,
  );
}

Map<String, dynamic> _$WakeCheckConsentRequestToJson(
  WakeCheckConsentRequest instance,
) => <String, dynamic>{
  'version': instance.version,
  'provider': instance.provider,
};
