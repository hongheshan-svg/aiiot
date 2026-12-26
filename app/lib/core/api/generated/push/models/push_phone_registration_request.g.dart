// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'push_phone_registration_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

PushPhoneRegistration$Request _$PushPhoneRegistration$RequestFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['platform', 'channel', 'token', 'locale', 'timezone'],
    requiredKeys: const ['platform', 'channel', 'token', 'locale', 'timezone'],
    disallowNullValues: const [
      'platform',
      'channel',
      'token',
      'locale',
      'timezone',
    ],
  );
  return PushPhoneRegistration$Request(
    platform: PushPhoneRegistration$Request._read_platform(json['platform']),
    channel: PushPhoneRegistration$Request._read_channel(json['channel']),
    token: json['token'] as String,
    locale: json['locale'] as String,
    timezone: json['timezone'] as String,
  );
}

Map<String, dynamic> _$PushPhoneRegistration$RequestToJson(
  PushPhoneRegistration$Request instance,
) => <String, dynamic>{
  'platform': ?PushPhoneRegistration$Request._write_platform(instance.platform),
  'channel': ?PushPhoneRegistration$Request._write_channel(instance.channel),
  'token': instance.token,
  'locale': instance.locale,
  'timezone': instance.timezone,
};
