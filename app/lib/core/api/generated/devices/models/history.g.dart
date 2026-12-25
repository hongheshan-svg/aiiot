// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'history.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

History _$HistoryFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const [
      'property',
      'from',
      'to',
      'width_seconds',
      'points',
      'buckets',
      'truncated',
    ],
    disallowNullValues: const [
      'property',
      'from',
      'to',
      'width_seconds',
      'points',
      'buckets',
      'truncated',
    ],
  );
  return History(
    property: json['property'] as String,
    from: History._read_from(json['from']),
    to: History._read_to(json['to']),
    widthSeconds: History._read_widthSeconds(json['width_seconds']),
    points: (json['points'] as List<dynamic>)
        .map((e) => HistoryPoint.fromJson(e as Map<String, dynamic>))
        .toList(),
    buckets: (json['buckets'] as List<dynamic>)
        .map((e) => HistoryBucket.fromJson(e as Map<String, dynamic>))
        .toList(),
    truncated: json['truncated'] as bool,
    additionalProperties: History._extras(json, 'additionalProperties') == null
        ? const {}
        : History._readExtras(History._extras(json, 'additionalProperties')),
  );
}

Map<String, dynamic> _$HistoryToJson(History instance) => <String, dynamic>{
  'property': instance.property,
  'from': ?History._write_from(instance.from),
  'to': ?History._write_to(instance.to),
  'width_seconds': ?History._write_widthSeconds(instance.widthSeconds),
  'points': instance.points.map((e) => e.toJson()).toList(),
  'buckets': instance.buckets.map((e) => e.toJson()).toList(),
  'truncated': instance.truncated,
};
