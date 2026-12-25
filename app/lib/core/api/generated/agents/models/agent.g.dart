// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'agent.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Agent _$AgentFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const [
      'id',
      'name',
      'description',
      'greeting',
      'language',
      'memory_enabled',
      'is_template',
      'created_at',
      'updated_at',
    ],
    disallowNullValues: const [
      'id',
      'name',
      'description',
      'greeting',
      'language',
      'memory_enabled',
      'is_template',
      'created_at',
      'updated_at',
    ],
  );
  return Agent(
    id: Agent._read_id(json['id']),
    name: json['name'] as String,
    avatarUrl: json['avatar_url'] as String?,
    description: json['description'] as String,
    personaPrompt: json['persona_prompt'] as String?,
    greeting: json['greeting'] as String,
    language: json['language'] as String,
    voiceId: Agent._read_voiceId(json['voice_id']),
    memoryEnabled: json['memory_enabled'] as bool,
    isTemplate: json['is_template'] as bool,
    createdAt: Agent._read_createdAt(json['created_at']),
    updatedAt: Agent._read_updatedAt(json['updated_at']),
    additionalProperties: Agent._extras(json, 'additionalProperties') == null
        ? const {}
        : Agent._readExtras(Agent._extras(json, 'additionalProperties')),
  );
}

Map<String, dynamic> _$AgentToJson(Agent instance) => <String, dynamic>{
  'id': ?Agent._write_id(instance.id),
  'name': instance.name,
  'avatar_url': ?instance.avatarUrl,
  'description': instance.description,
  'persona_prompt': ?instance.personaPrompt,
  'greeting': instance.greeting,
  'language': instance.language,
  'voice_id': ?Agent._write_voiceId(instance.voiceId),
  'memory_enabled': instance.memoryEnabled,
  'is_template': instance.isTemplate,
  'created_at': ?Agent._write_createdAt(instance.createdAt),
  'updated_at': ?Agent._write_updatedAt(instance.updatedAt),
};
