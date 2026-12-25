// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'firmware_release.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

FirmwareRelease _$FirmwareReleaseFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['version', 'size', 'force'],
    disallowNullValues: const ['version', 'size', 'force'],
  );
  return FirmwareRelease(
    version: json['version'] as String,
    size: FirmwareRelease._read_size(json['size']),
    releaseNotes: json['release_notes'] as String?,
    force: json['force'] as bool,
    additionalProperties:
        FirmwareRelease._extras(json, 'additionalProperties') == null
        ? const {}
        : FirmwareRelease._readExtras(
            FirmwareRelease._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$FirmwareReleaseToJson(FirmwareRelease instance) =>
    <String, dynamic>{
      'version': instance.version,
      'size': ?FirmwareRelease._write_size(instance.size),
      'release_notes': ?instance.releaseNotes,
      'force': instance.force,
    };
