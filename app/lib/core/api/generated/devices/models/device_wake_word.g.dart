// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'device_wake_word.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

DeviceWakeWord _$DeviceWakeWordFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const [
      'phrase',
      'language',
      'sensitivity',
      'chosen',
      'default',
      'applied_to_device',
      'recording',
      'second_check',
    ],
    disallowNullValues: const [
      'sensitivity',
      'default',
      'applied_to_device',
      'recording',
      'second_check',
    ],
  );
  return DeviceWakeWord(
    phrase: json['phrase'] as String?,
    language: json['language'] as String?,
    sensitivity: DeviceWakeWord._read_sensitivity(json['sensitivity']),
    chosen: DeviceWakeWord._read_chosen(json['chosen']),
    default2: DeviceWakeWord._read_default2(json['default']),
    appliedToDevice: json['applied_to_device'] as bool,
    recording: WakeRecording.fromJson(
      json['recording'] as Map<String, dynamic>,
    ),
    secondCheck: WakeCheck.fromJson(
      json['second_check'] as Map<String, dynamic>,
    ),
    additionalProperties:
        DeviceWakeWord._extras(json, 'additionalProperties') == null
        ? const {}
        : DeviceWakeWord._readExtras(
            DeviceWakeWord._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$DeviceWakeWordToJson(DeviceWakeWord instance) =>
    <String, dynamic>{
      'phrase': instance.phrase,
      'language': instance.language,
      'sensitivity': ?DeviceWakeWord._write_sensitivity(instance.sensitivity),
      'chosen': DeviceWakeWord._write_chosen(instance.chosen),
      'default': ?DeviceWakeWord._write_default2(instance.default2),
      'applied_to_device': instance.appliedToDevice,
      'recording': instance.recording.toJson(),
      'second_check': instance.secondCheck.toJson(),
    };
