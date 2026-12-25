// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'chat_session_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ChatSessionPage _$ChatSessionPageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['items', 'next_cursor'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return ChatSessionPage(
    items: (json['items'] as List<dynamic>)
        .map((e) => ChatSession.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: ChatSessionPage._read_nextCursor(json['next_cursor']),
    additionalProperties:
        ChatSessionPage._extras(json, 'additionalProperties') == null
        ? const {}
        : ChatSessionPage._readExtras(
            ChatSessionPage._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$ChatSessionPageToJson(ChatSessionPage instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': ?ChatSessionPage._write_nextCursor(instance.nextCursor),
    };
