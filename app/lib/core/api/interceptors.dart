import 'package:dio/dio.dart';

import '../errors/api_exception.dart';
import '../session/session_store.dart';
import '../session/token_refresher.dart';

/// Adds the headers every request carries.
class HeadersInterceptor extends Interceptor {
  HeadersInterceptor({required this.appKey, required this.language});

  final String appKey;
  final String Function() language;

  @override
  void onRequest(RequestOptions options, RequestInterceptorHandler handler) {
    options.headers['X-App-Key'] = appKey;
    options.headers['Accept-Language'] = language();
    handler.next(options);
  }
}

/// Adds the bearer token and, on a 401, refreshes once and retries.
///
/// The generated client states in `extra` which security an operation needs, so
/// sign-in and other public operations are left alone.
class AuthInterceptor extends Interceptor {
  AuthInterceptor({
    required this.dio,
    required this.store,
    required this.refresher,
  });

  /// Used to repeat the request.
  final Dio dio;
  final SessionStore store;
  final TokenRefresher refresher;

  static const _retried = 'aiiot.retried';
  static const _token = 'aiiot.token';

  static bool _needsToken(RequestOptions options) {
    final Object? security = options.extra['openapi.security'];
    return security is List && security.isNotEmpty;
  }

  @override
  void onRequest(RequestOptions options, RequestInterceptorHandler handler) {
    final token = store.current?.accessToken;
    if (_needsToken(options) && token != null) {
      options.headers['Authorization'] = 'Bearer $token';
      options.extra[_token] = token;
    }
    handler.next(options);
  }

  @override
  Future<void> onError(
    DioException err,
    ErrorInterceptorHandler handler,
  ) async {
    final options = err.requestOptions;
    if (err.response?.statusCode != 401 ||
        !_needsToken(options) ||
        options.extra[_retried] == true) {
      return handler.next(err);
    }
    try {
      await refresher.refresh(staleToken: options.extra[_token] as String?);
      options.extra[_retried] = true;
      final Object? data = options.data;
      // A form's streams can be read only once.
      if (data is FormData) options.data = data.clone();
      handler.resolve(await dio.fetch<dynamic>(options));
    } on DioException catch (error) {
      handler.next(error);
    } on ApiException catch (error) {
      handler.next(err.copyWith(error: error));
    }
  }
}
