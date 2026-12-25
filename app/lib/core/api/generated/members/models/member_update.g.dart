// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'member_update.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

MemberUpdate _$MemberUpdateFromJson(Map<String, dynamic> json) => MemberUpdate(
  name: MemberUpdate._read_name(json['name']),
  role: MemberUpdate._read_role(json['role']),
  avatarUrl: json['avatar_url'] as String?,
  additionalProperties:
      MemberUpdate._extras(json, 'additionalProperties') == null
      ? const {}
      : MemberUpdate._readExtras(
          MemberUpdate._extras(json, 'additionalProperties'),
        ),
);

Map<String, dynamic> _$MemberUpdateToJson(MemberUpdate instance) =>
    <String, dynamic>{
      'name': ?MemberUpdate._write_name(instance.name),
      'role': ?MemberUpdate._write_role(instance.role),
      'avatar_url': ?instance.avatarUrl,
    };
