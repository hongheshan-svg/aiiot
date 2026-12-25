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
    this.hotspotPrefix = '',
    this.portalAddress = '192.168.4.1',
  });

  factory AppConfig.fromEnvironment() => AppConfig(
    backend: resolveBackend(
      const String.fromEnvironment('AIIOT_BACKEND'),
      release: kReleaseMode,
    ),
    apiBaseUrl: const String.fromEnvironment(
      'AIIOT_API_BASE_URL',
      defaultValue: 'http://localhost:8080',
    ),
    appKey: const String.fromEnvironment(
      'AIIOT_APP_KEY',
      defaultValue: 'demo-app-key',
    ),
    hotspotPrefix: const String.fromEnvironment('AIIOT_HOTSPOT_PREFIX'),
    portalAddress: const String.fromEnvironment(
      'AIIOT_PORTAL_ADDRESS',
      defaultValue: '192.168.4.1',
    ),
  );

  /// The backend named at build time. When none is named, a release build talks
  /// to the server, so that the fake one and its demo accounts never ship by
  /// accident; other builds use the fake.
  static Backend resolveBackend(String name, {required bool release}) {
    if (name.isEmpty) return release ? Backend.http : Backend.fake;
    return Backend.values.asNameMap()[name] ??
        (throw ArgumentError.value(
          name,
          'AIIOT_BACKEND',
          'must be "fake" or "http"',
        ));
  }

  final Backend backend;

  /// Scheme, host and port of the platform, without the `/api/app/v1` path.
  final String apiBaseUrl;

  /// Identifies the brand. Not a secret.
  final String appKey;

  /// How the toy's setup hotspot is named. Empty when the firmware's prefix is
  /// not configured; the guide then does not mention one.
  final String hotspotPrefix;

  /// The toy's setup page within that hotspot.
  final String portalAddress;

  bool get isFake => backend == Backend.fake;
}

final appConfigProvider = Provider<AppConfig>(
  (ref) => AppConfig.fromEnvironment(),
);
