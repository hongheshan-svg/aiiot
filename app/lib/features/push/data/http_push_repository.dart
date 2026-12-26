import 'package:dio/dio.dart';

import '../../../core/api/http_call.dart';
import '../../../core/push/push_models.dart';
import '../domain/push_repository.dart';

/// By hand, as the contract does not have these operations yet (docs/push.md).
class HttpPushRepository implements PushRepository {
  const HttpPushRepository(this._dio);

  final Dio _dio;

  /// Tells `AuthInterceptor` to send the token, as the generated client does.
  static Options _signedIn() => Options(
    extra: {
      'openapi.security': [
        {'bearerAuth': <String>[]},
      ],
    },
  );

  static String _phone(String id) =>
      '/me/push/phones/${Uri.encodeComponent(id)}';

  @override
  Future<void> register(String installationId, PushPhone phone) => httpCall(
    () => _dio.put<void>(
      _phone(installationId),
      data: phone.toJson(),
      options: _signedIn(),
    ),
  );

  @override
  Future<void> unregister(String installationId) => httpCall(
    () => _dio.delete<void>(_phone(installationId), options: _signedIn()),
  );

  @override
  Future<PushPreferences> preferences() => httpCall(() async {
    final answer = await _dio.get<Map<String, Object?>>(
      '/me/push/preferences',
      options: _signedIn(),
    );
    return PushPreferences.fromJson(answer.data!);
  });

  @override
  Future<PushPreferences> update(PushPreferencesPatch patch) =>
      httpCall(() async {
        final answer = await _dio.patch<Map<String, Object?>>(
          '/me/push/preferences',
          data: patch.toJson(),
          options: _signedIn(),
        );
        return PushPreferences.fromJson(answer.data!);
      });

  @override
  Future<void> setMuted(String deviceId, {required bool muted}) =>
      httpCall(() async {
        final path = '/devices/${Uri.encodeComponent(deviceId)}/push-mute';
        muted
            ? await _dio.put<void>(path, options: _signedIn())
            : await _dio.delete<void>(path, options: _signedIn());
      });
}
