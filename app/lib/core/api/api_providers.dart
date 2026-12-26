import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../config/app_config.dart';
import '../fake/fake_client.dart';
import '../preferences/app_preferences.dart';
import '../session/session_store.dart';
import '../session/token_refresher.dart';
import 'generated/app_api.dart';
import 'http_call.dart';
import 'interceptors.dart';

/// The network layer below dio. Tests replace it.
final httpClientAdapterProvider = Provider<HttpClientAdapter?>((ref) => null);

Dio _buildDio(Ref ref) {
  final config = ref.watch(appConfigProvider);
  final dio = Dio(
    BaseOptions(
      baseUrl: '${config.apiBaseUrl}/api/app/v1',
      connectTimeout: const Duration(seconds: 10),
      // Longer than the 10 s the server waits for a device.
      receiveTimeout: const Duration(seconds: 20),
    ),
  );
  final adapter = ref.watch(httpClientAdapterProvider);
  if (adapter != null) dio.httpClientAdapter = adapter;
  dio.interceptors.add(
    HeadersInterceptor(
      appKey: config.appKey,
      language: () => ref.read(effectiveLocaleProvider).toLanguageTag(),
    ),
  );
  ref.onDispose(dio.close);
  return dio;
}

/// Exchanges a refresh token for a new pair, without going through
/// [AuthInterceptor].
final tokenRefresherProvider = Provider<TokenRefresher>((ref) {
  final TokenExchange exchange;
  if (ref.watch(appConfigProvider).isFake) {
    final server = ref.watch(fakeServerProvider);
    exchange = (token) => server.respond((backend) => backend.refresh(token));
  } else {
    final auth = AuthClient(_buildDio(ref));
    exchange = (token) => httpCall(
      () => auth.refreshTokens(body: RefreshRequest(refreshToken: token)),
    );
  }
  return TokenRefresher(
    store: ref.watch(sessionStoreProvider),
    exchange: exchange,
  );
});

/// The fully configured dio, for what the generated client does not cover.
final apiDioProvider = Provider<Dio>((ref) {
  final dio = _buildDio(ref);
  dio.interceptors.add(
    AuthInterceptor(
      dio: dio,
      store: ref.watch(sessionStoreProvider),
      refresher: ref.watch(tokenRefresherProvider),
    ),
  );
  return dio;
});

/// The generated client over [apiDioProvider].
final appApiProvider = Provider<AppApi>(
  (ref) => AppApi(ref.watch(apiDioProvider)),
);

/// The fake counterpart of [appApiProvider]: same token rules, no network.
final fakeClientProvider = Provider<FakeClient>(
  (ref) => FakeClient(
    server: ref.watch(fakeServerProvider),
    store: ref.watch(sessionStoreProvider),
    refresher: ref.watch(tokenRefresherProvider),
  ),
);

/// Builds a repository for the backend selected at build time.
T selectBackend<T>(
  Ref ref, {
  required T Function(FakeClient client) fake,
  required T Function(AppApi api) http,
}) => ref.watch(appConfigProvider).isFake
    ? fake(ref.watch(fakeClientProvider))
    : http(ref.watch(appApiProvider));
