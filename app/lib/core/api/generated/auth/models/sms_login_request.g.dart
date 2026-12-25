// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'sms_login_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

SmsLoginRequest _$SmsLoginRequestFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['phone', 'code'],
    disallowNullValues: const ['phone', 'code'],
  );
  return SmsLoginRequest(
    phone: SmsLoginRequest._read_phone(json['phone']),
    code: json['code'] as String,
    additionalProperties:
        SmsLoginRequest._extras(json, 'additionalProperties') == null
        ? const {}
        : SmsLoginRequest._readExtras(
            SmsLoginRequest._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$SmsLoginRequestToJson(SmsLoginRequest instance) =>
    <String, dynamic>{
      'phone': ?SmsLoginRequest._write_phone(instance.phone),
      'code': instance.code,
    };
