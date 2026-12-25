// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'token_pair.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

TokenPair _$TokenPairFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['access_token', 'refresh_token', 'expires_in', 'user'],
    disallowNullValues: const [
      'access_token',
      'refresh_token',
      'expires_in',
      'user',
    ],
  );
  return TokenPair(
    accessToken: json['access_token'] as String,
    refreshToken: json['refresh_token'] as String,
    expiresIn: TokenPair._read_expiresIn(json['expires_in']),
    user: User.fromJson(json['user'] as Map<String, dynamic>),
    additionalProperties:
        TokenPair._extras(json, 'additionalProperties') == null
        ? const {}
        : TokenPair._readExtras(
            TokenPair._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$TokenPairToJson(TokenPair instance) => <String, dynamic>{
  'access_token': instance.accessToken,
  'refresh_token': instance.refreshToken,
  'expires_in': ?TokenPair._write_expiresIn(instance.expiresIn),
  'user': instance.user.toJson(),
};
