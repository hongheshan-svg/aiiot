// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'invoke_service_result.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

InvokeServiceResult _$InvokeServiceResultFromJson(Map<String, dynamic> json) {
  $checkKeys(json, requiredKeys: const ['result']);
  return InvokeServiceResult(
    result: json['result'],
    additionalProperties:
        InvokeServiceResult._extras(json, 'additionalProperties') == null
        ? const {}
        : InvokeServiceResult._readExtras(
            InvokeServiceResult._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$InvokeServiceResultToJson(
  InvokeServiceResult instance,
) => <String, dynamic>{'result': instance.result};
