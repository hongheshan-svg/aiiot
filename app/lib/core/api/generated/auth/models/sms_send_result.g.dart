// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'sms_send_result.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

SmsSendResult _$SmsSendResultFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['resend_after', 'expires_in'],
    disallowNullValues: const ['resend_after', 'expires_in'],
  );
  return SmsSendResult(
    resendAfter: SmsSendResult._read_resendAfter(json['resend_after']),
    expiresIn: SmsSendResult._read_expiresIn(json['expires_in']),
    additionalProperties:
        SmsSendResult._extras(json, 'additionalProperties') == null
        ? const {}
        : SmsSendResult._readExtras(
            SmsSendResult._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$SmsSendResultToJson(SmsSendResult instance) =>
    <String, dynamic>{
      'resend_after': ?SmsSendResult._write_resendAfter(instance.resendAfter),
      'expires_in': ?SmsSendResult._write_expiresIn(instance.expiresIn),
    };
