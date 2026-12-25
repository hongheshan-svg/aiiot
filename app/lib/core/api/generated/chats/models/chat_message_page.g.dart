// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'chat_message_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ChatMessagePage _$ChatMessagePageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['items', 'next_cursor'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return ChatMessagePage(
    items: (json['items'] as List<dynamic>)
        .map((e) => ChatMessage.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: ChatMessagePage._read_nextCursor(json['next_cursor']),
    additionalProperties:
        ChatMessagePage._extras(json, 'additionalProperties') == null
        ? const {}
        : ChatMessagePage._readExtras(
            ChatMessagePage._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$ChatMessagePageToJson(ChatMessagePage instance) =>
    <String, dynamic>{
      'items': instance.items.map((e) => e.toJson()).toList(),
      'next_cursor': ?ChatMessagePage._write_nextCursor(instance.nextCursor),
    };
