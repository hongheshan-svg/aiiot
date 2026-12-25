// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'history_point.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

HistoryPoint _$HistoryPointFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['at', 'value', 'quality'],
    disallowNullValues: const ['at', 'quality'],
  );
  return HistoryPoint(
    at: HistoryPoint._read_at(json['at']),
    value: json['value'],
    quality: json['quality'] as String,
    additionalProperties:
        HistoryPoint._extras(json, 'additionalProperties') == null
        ? const {}
        : HistoryPoint._readExtras(
            HistoryPoint._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$HistoryPointToJson(HistoryPoint instance) =>
    <String, dynamic>{
      'at': ?HistoryPoint._write_at(instance.at),
      'value': instance.value,
      'quality': instance.quality,
    };
