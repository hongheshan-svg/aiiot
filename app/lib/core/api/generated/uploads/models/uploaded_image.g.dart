// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'uploaded_image.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

UploadedImage _$UploadedImageFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    requiredKeys: const ['url'],
    disallowNullValues: const ['url'],
  );
  return UploadedImage(
    url: json['url'] as String,
    additionalProperties:
        UploadedImage._extras(json, 'additionalProperties') == null
        ? const {}
        : UploadedImage._readExtras(
            UploadedImage._extras(json, 'additionalProperties'),
          ),
  );
}

Map<String, dynamic> _$UploadedImageToJson(UploadedImage instance) =>
    <String, dynamic>{'url': instance.url};
