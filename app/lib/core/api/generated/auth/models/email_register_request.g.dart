// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'email_register_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

EmailRegisterRequest _$EmailRegisterRequestFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['email', 'password', 'nickname'],
    disallowNullValues: const ['email', 'password', 'nickname'],
  );
  return EmailRegisterRequest(
    email: json['email'] as String,
    password: json['password'] as String,
    nickname: EmailRegisterRequest._read_nickname(json['nickname']),
    additionalProperties:
        EmailRegisterRequest._extras(json, 'additionalProperties') == null
        ? const {}
        : EmailRegisterRequest._readExtras(
            EmailRegisterRequest._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$EmailRegisterRequestToJson(
  EmailRegisterRequest instance,
) => <String, dynamic>{
  'email': instance.email,
  'password': instance.password,
  'nickname': ?EmailRegisterRequest._write_nickname(instance.nickname),
};
