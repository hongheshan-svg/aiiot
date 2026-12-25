// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'bind_device_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

BindDeviceRequest _$BindDeviceRequestFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['activation_code'],
    disallowNullValues: const ['activation_code'],
  );
  return BindDeviceRequest(
    activationCode: json['activation_code'] as String,
    name: BindDeviceRequest._read_name(json['name']),
    additionalProperties:
        BindDeviceRequest._extras(json, 'additionalProperties') == null
        ? const {}
        : BindDeviceRequest._readExtras(
            BindDeviceRequest._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$BindDeviceRequestToJson(BindDeviceRequest instance) =>
    <String, dynamic>{
      'activation_code': instance.activationCode,
      'name': ?BindDeviceRequest._write_name(instance.name),
    };
