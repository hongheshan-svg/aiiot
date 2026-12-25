// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'member.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Member _$MemberFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const [
      'id',
      'name',
      'role',
      'voiceprint',
      'created_at',
      'updated_at',
    ],
    disallowNullValues: const [
      'id',
      'name',
      'role',
      'voiceprint',
      'created_at',
      'updated_at',
    ],
  );
  return Member(
    id: Member._read_id(json['id']),
    name: json['name'] as String,
    role: Member._read_role(json['role']),
    avatarUrl: json['avatar_url'] as String?,
    voiceprint: Voiceprint.fromJson(json['voiceprint'] as Map<String, dynamic>),
    createdAt: Member._read_createdAt(json['created_at']),
    updatedAt: Member._read_updatedAt(json['updated_at']),
    additionalProperties: Member._extras(json, 'additionalProperties') == null
        ? const {}
        : Member._readExtras(Member._extras(json, 'additionalProperties')),
  );
}

Map<String, dynamic> _$MemberToJson(Member instance) => <String, dynamic>{
  'id': ?Member._write_id(instance.id),
  'name': instance.name,
  'role': ?Member._write_role(instance.role),
  'avatar_url': ?instance.avatarUrl,
  'voiceprint': instance.voiceprint.toJson(),
  'created_at': ?Member._write_createdAt(instance.createdAt),
  'updated_at': ?Member._write_updatedAt(instance.updatedAt),
};
