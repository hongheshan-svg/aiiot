// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'upload_image_request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

UploadImageRequest _$UploadImageRequestFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['file'],
    disallowNullValues: const ['file'],
  );
  return UploadImageRequest(
    file: json['file'] as String,
    additionalProperties:
        UploadImageRequest._extras(json, 'additionalProperties') == null
        ? const {}
        : UploadImageRequest._readExtras(
            UploadImageRequest._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$UploadImageRequestToJson(UploadImageRequest instance) =>
    <String, dynamic>{'file': instance.file};
