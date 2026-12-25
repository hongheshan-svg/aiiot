// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'user_update.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

UserUpdate _$UserUpdateFromJson(Map<String, dynamic> json) => UserUpdate(
  nickname: UserUpdate._read_nickname(json['nickname']),
  avatarUrl: json['avatar_url'] as String?,
  locale: json['locale'] as String?,
  country: json['country'] as String?,
  additionalProperties: UserUpdate._extras(json, 'additionalProperties') == null
      ? const {}
      : UserUpdate._readExtras(
          UserUpdate._extras(json, 'additionalProperties'),
        ),
);

Map<String, dynamic> _$UserUpdateToJson(UserUpdate instance) =>
    <String, dynamic>{
      'nickname': ?UserUpdate._write_nickname(instance.nickname),
      'avatar_url': ?instance.avatarUrl,
      'locale': ?instance.locale,
      'country': ?instance.country,
    };
