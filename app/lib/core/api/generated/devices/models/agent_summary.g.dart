// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'agent_summary.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AgentSummary _$AgentSummaryFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['id', 'name'],
    disallowNullValues: const ['id', 'name'],
  );
  return AgentSummary(
    id: AgentSummary._read_id(json['id']),
    name: json['name'] as String,
    avatarUrl: json['avatar_url'] as String?,
    additionalProperties:
        AgentSummary._extras(json, 'additionalProperties') == null
        ? const {}
        : AgentSummary._readExtras(
            AgentSummary._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$AgentSummaryToJson(AgentSummary instance) =>
    <String, dynamic>{
      'id': ?AgentSummary._write_id(instance.id),
      'name': instance.name,
      'avatar_url': ?instance.avatarUrl,
    };
