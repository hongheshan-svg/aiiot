// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'history_bucket.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

HistoryBucket _$HistoryBucketFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const [
      'start',
      'count',
      'bad',
      'min',
      'max',
      'avg',
      'first',
      'last',
    ],
    disallowNullValues: const ['start', 'count', 'bad'],
  );
  return HistoryBucket(
    start: HistoryBucket._read_start(json['start']),
    count: HistoryBucket._read_count(json['count']),
    bad: HistoryBucket._read_bad(json['bad']),
    min: json['min'] as num?,
    max: json['max'] as num?,
    avg: json['avg'] as num?,
    first: json['first'] as num?,
    last: json['last'] as num?,
    additionalProperties:
        HistoryBucket._extras(json, 'additionalProperties') == null
        ? const {}
        : HistoryBucket._readExtras(
            HistoryBucket._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$HistoryBucketToJson(HistoryBucket instance) =>
    <String, dynamic>{
      'start': ?HistoryBucket._write_start(instance.start),
      'count': ?HistoryBucket._write_count(instance.count),
      'bad': ?HistoryBucket._write_bad(instance.bad),
      'min': instance.min,
      'max': instance.max,
      'avg': instance.avg,
      'first': instance.first,
      'last': instance.last,
    };
