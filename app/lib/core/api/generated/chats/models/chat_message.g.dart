// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'chat_message.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ChatMessage _$ChatMessageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['id', 'session_id', 'role', 'text', 'created_at'],
    disallowNullValues: const [
      'id',
      'session_id',
      'role',
      'text',
      'created_at',
    ],
  );
  return ChatMessage(
    id: ChatMessage._read_id(json['id']),
    sessionId: ChatMessage._read_sessionId(json['session_id']),
    role: ChatMessage._read_role(json['role']),
    text: json['text'] as String,
    audioUrl: json['audio_url'] as String?,
    emotion: json['emotion'] as String?,
    toolName: json['tool_name'] as String?,
    speakerMemberId: ChatMessage._read_speakerMemberId(
      json['speaker_member_id'],
    ),
    speakerName: json['speaker_name'] as String?,
    createdAt: ChatMessage._read_createdAt(json['created_at']),
    additionalProperties:
        ChatMessage._extras(json, 'additionalProperties') == null
        ? const {}
        : ChatMessage._readExtras(
            ChatMessage._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$ChatMessageToJson(ChatMessage instance) =>
    <String, dynamic>{
      'id': ?ChatMessage._write_id(instance.id),
      'session_id': ?ChatMessage._write_sessionId(instance.sessionId),
      'role': ?ChatMessage._write_role(instance.role),
      'text': instance.text,
      'audio_url': ?instance.audioUrl,
      'emotion': ?instance.emotion,
      'tool_name': ?instance.toolName,
      'speaker_member_id': ?ChatMessage._write_speakerMemberId(
        instance.speakerMemberId,
      ),
      'speaker_name': ?instance.speakerName,
      'created_at': ?ChatMessage._write_createdAt(instance.createdAt),
    };
