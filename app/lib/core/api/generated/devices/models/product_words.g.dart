// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'product_words.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ProductWords _$ProductWordsFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['thing', 'bind', 'unbind'],
    disallowNullValues: const ['thing', 'bind', 'unbind'],
  );
  return ProductWords(
    thing: json['thing'] as String,
    bind: json['bind'] as String,
    unbind: json['unbind'] as String,
    additionalProperties:
        ProductWords._extras(json, 'additionalProperties') == null
        ? const {}
        : ProductWords._readExtras(
            ProductWords._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$ProductWordsToJson(ProductWords instance) =>
    <String, dynamic>{
      'thing': instance.thing,
      'bind': instance.bind,
      'unbind': instance.unbind,
    };
