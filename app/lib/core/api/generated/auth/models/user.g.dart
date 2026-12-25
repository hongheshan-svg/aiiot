// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'user.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

User _$UserFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['id', 'nickname', 'created_at'],
    disallowNullValues: const ['id', 'nickname', 'created_at'],
  );
  return User(
    id: User._read_id(json['id']),
    phone: json['phone'] as String?,
    email: json['email'] as String?,
    nickname: json['nickname'] as String,
    avatarUrl: json['avatar_url'] as String?,
    locale: json['locale'] as String?,
    country: json['country'] as String?,
    createdAt: User._read_createdAt(json['created_at']),
    additionalProperties: User._extras(json, 'additionalProperties') == null
        ? const {}
        : User._readExtras(User._extras(json, 'additionalProperties')),
  );
}

Map<String, dynamic> _$UserToJson(User instance) => <String, dynamic>{
  'id': ?User._write_id(instance.id),
  'phone': ?instance.phone,
  'email': ?instance.email,
  'nickname': instance.nickname,
  'avatar_url': ?instance.avatarUrl,
  'locale': ?instance.locale,
  'country': ?instance.country,
  'created_at': ?User._write_createdAt(instance.createdAt),
};
