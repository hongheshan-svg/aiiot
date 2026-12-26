// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wake_sensitivity_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WakeSensitivityRequest _$WakeSensitivityRequestFromJson(
  Map<String, dynamic> json,
) {
  $checkKeys(
    json,
    allowedKeys: const ['sensitivity'],
    requiredKeys: const ['sensitivity'],
  );
  return WakeSensitivityRequest(
    sensitivity: WakeSensitivityRequest._read_sensitivity(json['sensitivity']),
  );
}

Map<String, dynamic> _$WakeSensitivityRequestToJson(
  WakeSensitivityRequest instance,
) => <String, dynamic>{
  'sensitivity': WakeSensitivityRequest._write_sensitivity(
    instance.sensitivity,
  ),
};
