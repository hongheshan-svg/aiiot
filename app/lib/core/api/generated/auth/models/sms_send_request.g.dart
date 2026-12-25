// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'sms_send_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

SmsSendRequest _$SmsSendRequestFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['phone'],
    disallowNullValues: const ['phone'],
  );
  return SmsSendRequest(
    phone: SmsSendRequest._read_phone(json['phone']),
    additionalProperties:
        SmsSendRequest._extras(json, 'additionalProperties') == null
        ? const {}
        : SmsSendRequest._readExtras(
            SmsSendRequest._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$SmsSendRequestToJson(SmsSendRequest instance) =>
    <String, dynamic>{'phone': ?SmsSendRequest._write_phone(instance.phone)};
