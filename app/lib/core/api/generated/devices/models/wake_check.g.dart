// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wake_check.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WakeCheck _$WakeCheckFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const [
      'state',
      'lapsed_reason',
      'provider_id',
      'available',
      'version',
      'granted',
      'granted_at',
      'purpose',
      'sent_to',
      'provider_name',
      'kept_by_platform',
    ],
    disallowNullValues: const [
      'state',
      'available',
      'granted',
      'purpose',
      'sent_to',
      'kept_by_platform',
    ],
  );
  return WakeCheck(
    state: WakeCheck._read_state(json['state']),
    lapsedReason: WakeCheck._read_lapsedReason(json['lapsed_reason']),
    providerId: json['provider_id'] as String?,
    available: json['available'] as bool,
    version: json['version'] as String?,
    granted: json['granted'] as bool,
    grantedAt: WakeCheck._read_grantedAt(json['granted_at']),
    purpose: WakeCheck._read_purpose(json['purpose']),
    sentTo: WakeCheck._read_sentTo(json['sent_to']),
    providerName: json['provider_name'] as String?,
    keptByPlatform: json['kept_by_platform'] as bool,
    additionalProperties:
        WakeCheck._extras(json, 'additionalProperties') == null
        ? const {}
        : WakeCheck._readExtras(
            WakeCheck._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$WakeCheckToJson(WakeCheck instance) => <String, dynamic>{
  'state': ?WakeCheck._write_state(instance.state),
  'lapsed_reason': WakeCheck._write_lapsedReason(instance.lapsedReason),
  'provider_id': instance.providerId,
  'available': instance.available,
  'version': instance.version,
  'granted': instance.granted,
  'granted_at': WakeCheck._write_grantedAt(instance.grantedAt),
  'purpose': ?WakeCheck._write_purpose(instance.purpose),
  'sent_to': ?WakeCheck._write_sentTo(instance.sentTo),
  'provider_name': instance.providerName,
  'kept_by_platform': instance.keptByPlatform,
};
