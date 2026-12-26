// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wake_recording.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WakeRecording _$WakeRecordingFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const [
      'state',
      'lapsed_reason',
      'retention_days',
      'earlier_count',
      'earlier_covered',
      'available',
      'version',
      'granted',
      'granted_at',
      'count',
    ],
    disallowNullValues: const [
      'state',
      'retention_days',
      'earlier_count',
      'earlier_covered',
      'available',
      'granted',
      'count',
    ],
  );
  return WakeRecording(
    state: WakeRecording._read_state(json['state']),
    lapsedReason: WakeRecording._read_lapsedReason(json['lapsed_reason']),
    retentionDays: WakeRecording._read_retentionDays(json['retention_days']),
    earlierCount: WakeRecording._read_earlierCount(json['earlier_count']),
    earlierCovered: json['earlier_covered'] as bool,
    available: json['available'] as bool,
    version: json['version'] as String?,
    granted: json['granted'] as bool,
    grantedAt: WakeRecording._read_grantedAt(json['granted_at']),
    count: WakeRecording._read_count(json['count']),
    additionalProperties:
        WakeRecording._extras(json, 'additionalProperties') == null
        ? const {}
        : WakeRecording._readExtras(
            WakeRecording._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$WakeRecordingToJson(
  WakeRecording instance,
) => <String, dynamic>{
  'state': ?WakeRecording._write_state(instance.state),
  'lapsed_reason': WakeRecording._write_lapsedReason(instance.lapsedReason),
  'retention_days': ?WakeRecording._write_retentionDays(instance.retentionDays),
  'earlier_count': ?WakeRecording._write_earlierCount(instance.earlierCount),
  'earlier_covered': instance.earlierCovered,
  'available': instance.available,
  'version': instance.version,
  'granted': instance.granted,
  'granted_at': WakeRecording._write_grantedAt(instance.grantedAt),
  'count': ?WakeRecording._write_count(instance.count),
};
