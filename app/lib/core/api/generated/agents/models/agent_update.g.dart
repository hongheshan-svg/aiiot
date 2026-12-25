// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'agent_update.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

AgentUpdate _$AgentUpdateFromJson(Map<String, dynamic> json) => AgentUpdate(
  name: AgentUpdate._read_name(json['name']),
  avatarUrl: json['avatar_url'] as String?,
  description: json['description'] as String?,
  personaPrompt: json['persona_prompt'] as String?,
  greeting: json['greeting'] as String?,
  language: json['language'] as String?,
  voiceId: json['voice_id'] as String?,
  memoryEnabled: json['memory_enabled'] as bool?,
  additionalProperties:
      AgentUpdate._extras(json, 'additionalProperties') == null
      ? const {}
      : AgentUpdate._readExtras(
          AgentUpdate._extras(json, 'additionalProperties'),
        ),
);

Map<String, dynamic> _$AgentUpdateToJson(AgentUpdate instance) =>
    <String, dynamic>{
      'name': ?AgentUpdate._write_name(instance.name),
      'avatar_url': ?instance.avatarUrl,
      'description': ?instance.description,
      'persona_prompt': ?instance.personaPrompt,
      'greeting': ?instance.greeting,
      'language': ?instance.language,
      'voice_id': ?instance.voiceId,
      'memory_enabled': ?instance.memoryEnabled,
    };
