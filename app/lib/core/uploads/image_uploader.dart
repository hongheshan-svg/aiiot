import 'dart:typed_data';

import 'package:dio/dio.dart' show MultipartFile;
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../api/api.dart';
import '../api/api_providers.dart';
import '../api/http_call.dart';
import '../fake/fake_client.dart';

/// Uploads an avatar for a user or an agent.
abstract interface class ImageUploader {
  /// Returns the URL to store in `avatar_url`.
  Future<String> upload(Uint8List bytes, {required String fileName});
}

class HttpImageUploader implements ImageUploader {
  const HttpImageUploader(this._api);

  final AppApi _api;

  @override
  Future<String> upload(Uint8List bytes, {required String fileName}) {
    final key = newIdempotencyKey();
    return httpCall(() async {
      final image = await _api.uploads.uploadImage(
        file: MultipartFile.fromBytes(bytes, filename: fileName),
        idempotencyKey: key,
      );
      return image.url;
    });
  }
}

class FakeImageUploader implements ImageUploader {
  const FakeImageUploader(this._client);

  final FakeClient _client;

  @override
  Future<String> upload(Uint8List bytes, {required String fileName}) =>
      _client.call((backend, account) {
        if (bytes.length > 5 * 1024 * 1024) {
          throw ApiException.known(ErrorCode.uploadTooLarge, 413);
        }
        // A data URL shows the picked image without a server.
        return Uri.dataFromBytes(bytes, mimeType: 'image/png').toString();
      });
}

final imageUploaderProvider = Provider<ImageUploader>(
  (ref) => selectBackend(
    ref,
    fake: FakeImageUploader.new,
    http: HttpImageUploader.new,
  ),
);
