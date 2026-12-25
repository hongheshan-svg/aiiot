import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

enum Backend { fake, http }

/// Build-time configuration, set with `--dart-define`.
@immutable
class AppConfig {
  const AppConfig({
    required this.backend,
    this.apiBaseUrl = 'http://localhost:8080',
    this.appKey = 'demo-app-key',
  });

  factory AppConfig.fromEnvironment() {
    const backend = String.fromEnvironment(
      'AIIOT_BACKEND',
      defaultValue: 'fake',
    );
    return AppConfig(
      backend: Backend.values.firstWhere(
        (value) => value.name == backend,
        orElse: () => throw ArgumentError.value(
          backend,
          'AIIOT_BACKEND',
          'must be "fake" or "http"',
        ),
      ),
      apiBaseUrl: const String.fromEnvironment(
        'AIIOT_API_BASE_URL',
        defaultValue: 'http://localhost:8080',
      ),
      appKey: const String.fromEnvironment(
        'AIIOT_APP_KEY',
        defaultValue: 'demo-app-key',
      ),
    );
  }

  final Backend backend;

  /// Scheme, host and port of the platform, without the `/api/app/v1` path.
  final String apiBaseUrl;

  /// Identifies the brand. Not a secret.
  final String appKey;

  bool get isFake => backend == Backend.fake;
}

final appConfigProvider = Provider<AppConfig>(
  (ref) => AppConfig.fromEnvironment(),
);
