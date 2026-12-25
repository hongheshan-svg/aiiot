// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'problem.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Problem _$ProblemFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['type', 'title', 'status', 'code'],
    disallowNullValues: const ['type', 'title', 'status', 'code'],
  );
  return Problem(
    type: json['type'] as String,
    title: json['title'] as String,
    status: Problem._read_status(json['status']),
    detail: json['detail'] as String?,
    code: Problem._read_code(json['code']),
    requestId: json['request_id'] as String?,
    errors: (json['errors'] as List<dynamic>?)
        ?.map((e) => FieldError.fromJson(e as Map<String, dynamic>))
        .toList(),
    additionalProperties: Problem._extras(json, 'additionalProperties') == null
        ? const {}
        : Problem._readExtras(Problem._extras(json, 'additionalProperties')),
  );
}

Map<String, dynamic> _$ProblemToJson(Problem instance) => <String, dynamic>{
  'type': instance.type,
  'title': instance.title,
  'status': ?Problem._write_status(instance.status),
  'detail': ?instance.detail,
  'code': ?Problem._write_code(instance.code),
  'request_id': ?instance.requestId,
  'errors': ?instance.errors?.map((e) => e.toJson()).toList(),
};
