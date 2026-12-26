// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'device_firmware.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

DeviceFirmware _$DeviceFirmwareFromJson(Map<String, dynamic> json) =>
    DeviceFirmware(
      currentVersion: json['current_version'] as String?,
      available: json['available'] == null
          ? null
          : FirmwareRelease.fromJson(json['available'] as Map<String, dynamic>),
      upgradeStatus: DeviceFirmware._read_upgradeStatus(json['upgrade_status']),
      upgradeReason: json['upgrade_reason'] as String?,
      additionalProperties:
          DeviceFirmware._extras(json, 'additionalProperties') == null
          ? const {}
          : DeviceFirmware._readExtras(
              DeviceFirmware._extras(json, 'additionalProperties'),
            ),
    );

Map<String, dynamic> _$DeviceFirmwareToJson(DeviceFirmware instance) =>
    <String, dynamic>{
      'current_version': ?instance.currentVersion,
      'available': ?instance.available?.toJson(),
      'upgrade_status': ?DeviceFirmware._write_upgradeStatus(
        instance.upgradeStatus,
      ),
      'upgrade_reason': ?instance.upgradeReason,
    };
