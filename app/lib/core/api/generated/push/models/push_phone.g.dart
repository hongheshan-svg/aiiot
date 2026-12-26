// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'push_phone.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PushPhone _$PushPhoneFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const [
      'installation_id',
      'platform',
      'channel',
      'locale',
      'timezone',
      'last_seen_at',
    ],
    requiredKeys: const [
      'installation_id',
      'platform',
      'channel',
      'locale',
      'timezone',
      'last_seen_at',
    ],
    disallowNullValues: const [
      'installation_id',
      'platform',
      'channel',
      'locale',
      'timezone',
      'last_seen_at',
    ],
  );
  return PushPhone(
    installationId: json['installation_id'] as String,
    platform: PushPhone._read_platform(json['platform']),
    channel: PushPhone._read_channel(json['channel']),
    locale: json['locale'] as String,
    timezone: json['timezone'] as String,
    lastSeenAt: PushPhone._read_lastSeenAt(json['last_seen_at']),
  );
}

Map<String, dynamic> _$PushPhoneToJson(PushPhone instance) => <String, dynamic>{
  'installation_id': instance.installationId,
  'platform': ?PushPhone._write_platform(instance.platform),
  'channel': ?PushPhone._write_channel(instance.channel),
  'locale': instance.locale,
  'timezone': instance.timezone,
  'last_seen_at': ?PushPhone._write_lastSeenAt(instance.lastSeenAt),
};
