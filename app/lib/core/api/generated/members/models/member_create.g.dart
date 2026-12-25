// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'member_create.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

MemberCreate _$MemberCreateFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['name', 'role'],
    disallowNullValues: const ['name', 'role'],
  );
  return MemberCreate(
    name: MemberCreate._read_name(json['name']),
    role: MemberCreate._read_role(json['role']),
    avatarUrl: json['avatar_url'] as String?,
    additionalProperties:
        MemberCreate._extras(json, 'additionalProperties') == null
        ? const {}
        : MemberCreate._readExtras(
            MemberCreate._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$MemberCreateToJson(MemberCreate instance) =>
    <String, dynamic>{
      'name': ?MemberCreate._write_name(instance.name),
      'role': ?MemberCreate._write_role(instance.role),
      'avatar_url': ?instance.avatarUrl,
    };
