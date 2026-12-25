// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'product_display.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ProductDisplay _$ProductDisplayFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['module', 'icon', 'accent_color', 'words', 'card'],
    disallowNullValues: const ['module', 'icon', 'words', 'card'],
  );
  return ProductDisplay(
    module: json['module'] as String,
    icon: json['icon'] as String,
    accentColor: json['accent_color'] as String?,
    words: ProductWords.fromJson(json['words'] as Map<String, dynamic>),
    card: (json['card'] as List<dynamic>)
        .map((e) => ThingProperty.fromJson(e as Map<String, dynamic>))
        .toList(),
    sections: (json['sections'] as List<dynamic>?)
        ?.map((e) => DisplaySection.fromJson(e as Map<String, dynamic>))
        .toList(),
    additionalProperties:
        ProductDisplay._extras(json, 'additionalProperties') == null
        ? const {}
        : ProductDisplay._readExtras(
            ProductDisplay._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$ProductDisplayToJson(ProductDisplay instance) =>
    <String, dynamic>{
      'module': instance.module,
      'icon': instance.icon,
      'accent_color': instance.accentColor,
      'words': instance.words.toJson(),
      'card': instance.card.map((e) => e.toJson()).toList(),
      'sections': ?instance.sections?.map((e) => e.toJson()).toList(),
    };
