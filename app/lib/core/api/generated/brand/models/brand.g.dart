// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'brand.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Brand _$BrandFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const [
      'name',
      'primary_color',
      'dark_mode',
      'features',
      'default_locale',
      'supported_locales',
      'phone_calling_codes',
      'regions',
      'terms_version',
      'voice_clone_limit',
    ],
    disallowNullValues: const [
      'name',
      'primary_color',
      'dark_mode',
      'features',
      'default_locale',
      'supported_locales',
      'phone_calling_codes',
      'regions',
      'terms_version',
      'voice_clone_limit',
    ],
  );
  return Brand(
    name: json['name'] as String,
    logoUrl: json['logo_url'] as String?,
    primaryColor: Brand._read_primaryColor(json['primary_color']),
    secondaryColor: Brand._read_secondaryColor(json['secondary_color']),
    darkMode: Brand._read_darkMode(json['dark_mode']),
    supportUrl: json['support_url'] as String?,
    privacyUrl: json['privacy_url'] as String?,
    termsUrl: json['terms_url'] as String?,
    features: (json['features'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    defaultLocale: json['default_locale'] as String,
    supportedLocales: (json['supported_locales'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    phoneCallingCodes: (json['phone_calling_codes'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    regions: (json['regions'] as List<dynamic>)
        .map((e) => Region.fromJson(e as Map<String, dynamic>))
        .toList(),
    termsVersion: json['terms_version'] as String,
    voiceCloneLimit: Brand._read_voiceCloneLimit(json['voice_clone_limit']),
    additionalProperties: Brand._extras(json, 'additionalProperties') == null
        ? const {}
        : Brand._readExtras(Brand._extras(json, 'additionalProperties')),
  );
}

Map<String, dynamic> _$BrandToJson(Brand instance) => <String, dynamic>{
  'name': instance.name,
  'logo_url': ?instance.logoUrl,
  'primary_color': ?Brand._write_primaryColor(instance.primaryColor),
  'secondary_color': ?Brand._write_secondaryColor(instance.secondaryColor),
  'dark_mode': ?Brand._write_darkMode(instance.darkMode),
  'support_url': ?instance.supportUrl,
  'privacy_url': ?instance.privacyUrl,
  'terms_url': ?instance.termsUrl,
  'features': instance.features,
  'default_locale': instance.defaultLocale,
  'supported_locales': instance.supportedLocales,
  'phone_calling_codes': instance.phoneCallingCodes,
  'regions': instance.regions.map((e) => e.toJson()).toList(),
  'terms_version': instance.termsVersion,
  'voice_clone_limit': ?Brand._write_voiceCloneLimit(instance.voiceCloneLimit),
};
