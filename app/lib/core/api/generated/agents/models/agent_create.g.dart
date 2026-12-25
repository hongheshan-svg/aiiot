// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'agent_create.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AgentCreate _$AgentCreateFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['name', 'persona_prompt'],
    disallowNullValues: const ['name', 'persona_prompt'],
  );
  return AgentCreate(
    name: AgentCreate._read_name(json['name']),
    avatarUrl: json['avatar_url'] as String?,
    description: json['description'] as String?,
    personaPrompt: json['persona_prompt'] as String,
    greeting: json['greeting'] as String?,
    language: json['language'] as String?,
    voiceId: AgentCreate._read_voiceId(json['voice_id']),
    memoryEnabled: json['memory_enabled'] as bool?,
    additionalProperties:
        AgentCreate._extras(json, 'additionalProperties') == null
        ? const {}
        : AgentCreate._readExtras(
            AgentCreate._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$AgentCreateToJson(AgentCreate instance) =>
    <String, dynamic>{
      'name': ?AgentCreate._write_name(instance.name),
      'avatar_url': ?instance.avatarUrl,
      'description': ?instance.description,
      'persona_prompt': instance.personaPrompt,
      'greeting': ?instance.greeting,
      'language': ?instance.language,
      'voice_id': ?AgentCreate._write_voiceId(instance.voiceId),
      'memory_enabled': ?instance.memoryEnabled,
    };
