// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'device_update.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

DeviceUpdate _$DeviceUpdateFromJson(Map<String, dynamic> json) => DeviceUpdate(
  name: DeviceUpdate._read_name(json['name']),
  agentId: DeviceUpdate._read_agentId(json['agent_id']),
  voiceLock: DeviceUpdate._read_voiceLock(json['voice_lock']),
  additionalProperties:
      DeviceUpdate._extras(json, 'additionalProperties') == null
      ? const {}
      : DeviceUpdate._readExtras(
          DeviceUpdate._extras(json, 'additionalProperties'),
        ),
);

Map<String, dynamic> _$DeviceUpdateToJson(DeviceUpdate instance) =>
    <String, dynamic>{
      'name': ?DeviceUpdate._write_name(instance.name),
      'agent_id': ?DeviceUpdate._write_agentId(instance.agentId),
      'voice_lock': ?DeviceUpdate._write_voiceLock(instance.voiceLock),
    };
