// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'product_summary.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ProductSummary _$ProductSummaryFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['id', 'name', 'category', 'capabilities'],
    disallowNullValues: const ['id', 'name', 'category', 'capabilities'],
  );
  return ProductSummary(
    id: ProductSummary._read_id(json['id']),
    name: json['name'] as String,
    category: json['category'] as String,
    capabilities: (json['capabilities'] as List<dynamic>)
        .map((e) => e as String)
        .toList(),
    additionalProperties:
        ProductSummary._extras(json, 'additionalProperties') == null
        ? const {}
        : ProductSummary._readExtras(
            ProductSummary._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$ProductSummaryToJson(ProductSummary instance) =>
    <String, dynamic>{
      'id': ?ProductSummary._write_id(instance.id),
      'name': instance.name,
      'category': instance.category,
      'capabilities': instance.capabilities,
    };
