// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'chat_session.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ChatSession _$ChatSessionFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['id', 'device_id', 'started_at', 'turn_count'],
    disallowNullValues: const ['id', 'device_id', 'started_at', 'turn_count'],
  );
  return ChatSession(
    id: ChatSession._read_id(json['id']),
    deviceId: ChatSession._read_deviceId(json['device_id']),
    agent: json['agent'] == null
        ? null
        : AgentSummary.fromJson(json['agent'] as Map<String, dynamic>),
    startedAt: ChatSession._read_startedAt(json['started_at']),
    endedAt: ChatSession._read_endedAt(json['ended_at']),
    turnCount: ChatSession._read_turnCount(json['turn_count']),
    summary: json['summary'] as String?,
    additionalProperties:
        ChatSession._extras(json, 'additionalProperties') == null
        ? const {}
        : ChatSession._readExtras(
            ChatSession._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$ChatSessionToJson(ChatSession instance) =>
    <String, dynamic>{
      'id': ?ChatSession._write_id(instance.id),
      'device_id': ?ChatSession._write_deviceId(instance.deviceId),
      'agent': ?instance.agent?.toJson(),
      'started_at': ?ChatSession._write_startedAt(instance.startedAt),
      'ended_at': ?ChatSession._write_endedAt(instance.endedAt),
      'turn_count': ?ChatSession._write_turnCount(instance.turnCount),
      'summary': ?instance.summary,
    };
