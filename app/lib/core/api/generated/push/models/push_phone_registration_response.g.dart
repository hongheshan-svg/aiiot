// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'push_phone_registration_response.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PushPhoneRegistration$Response _$PushPhoneRegistration$ResponseFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['platform', 'channel', 'locale', 'timezone'],
    requiredKeys: const ['platform', 'channel', 'locale', 'timezone'],
    disallowNullValues: const ['platform', 'channel', 'locale', 'timezone'],
  );
  return PushPhoneRegistration$Response(
    platform: PushPhoneRegistration$Response._read_platform(json['platform']),
    channel: PushPhoneRegistration$Response._read_channel(json['channel']),
    locale: json['locale'] as String,
    timezone: json['timezone'] as String,
  );
}

Map<String, dynamic> _$PushPhoneRegistration$ResponseToJson(
  PushPhoneRegistration$Response instance,
) => <String, dynamic>{
  'platform': ?PushPhoneRegistration$Response._write_platform(
    instance.platform,
  ),
  'channel': ?PushPhoneRegistration$Response._write_channel(instance.channel),
  'locale': instance.locale,
  'timezone': instance.timezone,
};
