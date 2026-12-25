// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'agent_page.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AgentPage _$AgentPageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['items', 'next_cursor'],
    disallowNullValues: const ['items', 'next_cursor'],
  );
  return AgentPage(
    items: (json['items'] as List<dynamic>)
        .map((e) => Agent.fromJson(e as Map<String, dynamic>))
        .toList(),
    nextCursor: AgentPage._read_nextCursor(json['next_cursor']),
    additionalProperties:
        AgentPage._extras(json, 'additionalProperties') == null
        ? const {}
        : AgentPage._readExtras(
            AgentPage._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$AgentPageToJson(AgentPage instance) => <String, dynamic>{
  'items': instance.items.map((e) => e.toJson()).toList(),
  'next_cursor': ?AgentPage._write_nextCursor(instance.nextCursor),
};
