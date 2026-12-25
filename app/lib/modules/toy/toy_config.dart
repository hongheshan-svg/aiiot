import 'package:flutter_riverpod/flutter_riverpod.dart';

/// How the toys' firmware sets itself up, set with `--dart-define`.
class ToyConfig {
  const ToyConfig({
    this.hotspotPrefix = '',
    this.portalAddress = '192.168.4.1',
  });

  factory ToyConfig.fromEnvironment() => const ToyConfig(
    hotspotPrefix: String.fromEnvironment('AIIOT_HOTSPOT_PREFIX'),
    portalAddress: String.fromEnvironment(
      'AIIOT_PORTAL_ADDRESS',
      defaultValue: '192.168.4.1',
    ),
  );

  /// How the toy's setup hotspot is named. Empty when the firmware's prefix is
  /// not configured; the guide then does not mention one.
  final String hotspotPrefix;

  /// The toy's setup page within that hotspot.
  final String portalAddress;
}

final toyConfigProvider = Provider<ToyConfig>(
  (ref) => ToyConfig.fromEnvironment(),
);
