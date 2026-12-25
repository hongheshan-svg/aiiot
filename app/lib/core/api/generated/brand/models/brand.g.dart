// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'brand.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Brand _$BrandFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['name', 'primary_color', 'dark_mode', 'features'],
    disallowNullValues: const [
      'name',
      'primary_color',
      'dark_mode',
      'features',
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
};
