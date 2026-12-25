// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'invoke_service_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

InvokeServiceRequest _$InvokeServiceRequestFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['arguments'],
    disallowNullValues: const ['arguments'],
  );
  return InvokeServiceRequest(
    arguments: json['arguments'] as Map<String, dynamic>,
    additionalProperties:
        InvokeServiceRequest._extras(json, 'additionalProperties') == null
        ? const {}
        : InvokeServiceRequest._readExtras(
            InvokeServiceRequest._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$InvokeServiceRequestToJson(
  InvokeServiceRequest instance,
) => <String, dynamic>{'arguments': instance.arguments};
