// The push part of the app API, written by hand from docs/push.md until the
// contract has it and the client can be generated.

import 'package:flutter/foundation.dart';

/// The levels of `min_severity`, lowest first.
const pushSeverities = ['info', 'warning', 'critical'];

/// What `PUT /me/push/phones/{installation_id}` sends.
@immutable
class PushPhone {
  const PushPhone({
    required this.platform,
    required this.channel,
    required this.token,
    required this.locale,
    required this.timezone,
  });

  final String platform;
  final String channel;
  final String token;
  final String locale;
  final String timezone;

  Map<String, Object?> toJson() => {
    'platform': platform,
    'channel': channel,
    'token': token,
    'locale': locale,
    'timezone': timezone,
  };

  /// Without the token, so that it cannot slip into a log.
  @override
  String toString() => 'PushPhone($platform, $channel, $locale, $timezone)';
}

@immutable
class PushPreferences {
  const PushPreferences({
    this.enabled = true,
    this.minSeverity = 'info',
    this.quietEnabled = true,
    this.quietStart = '22:00',
    this.quietEnd = '08:00',
    this.timezone,
    this.mutedDeviceIds = const [],
  });

  factory PushPreferences.fromJson(Map<String, Object?> json) {
    final quiet = json['quiet_hours']! as Map<String, Object?>;
    return PushPreferences(
      enabled: json['enabled']! as bool,
      minSeverity: json['min_severity']! as String,
      quietEnabled: quiet['enabled']! as bool,
      quietStart: quiet['start']! as String,
      quietEnd: quiet['end']! as String,
      timezone: json['timezone'] as String?,
      mutedDeviceIds: [
        ...(json['muted_device_ids']! as List<Object?>).cast<String>(),
      ],
    );
  }

  final bool enabled;
  final String minSeverity;
  final bool quietEnabled;

  /// `HH:MM`; may run past midnight.
  final String quietStart;
  final String quietEnd;

  /// Null follows the phone.
  final String? timezone;
  final List<String> mutedDeviceIds;

  PushPreferences copyWith({
    bool? enabled,
    String? minSeverity,
    bool? quietEnabled,
    String? quietStart,
    String? quietEnd,
    String? Function()? timezone,
    List<String>? mutedDeviceIds,
  }) => PushPreferences(
    enabled: enabled ?? this.enabled,
    minSeverity: minSeverity ?? this.minSeverity,
    quietEnabled: quietEnabled ?? this.quietEnabled,
    quietStart: quietStart ?? this.quietStart,
    quietEnd: quietEnd ?? this.quietEnd,
    timezone: timezone == null ? this.timezone : timezone(),
    mutedDeviceIds: mutedDeviceIds ?? this.mutedDeviceIds,
  );
}

/// The fields of `PATCH /me/push/preferences` to change; null leaves one.
@immutable
class PushPreferencesPatch {
  const PushPreferencesPatch({
    this.enabled,
    this.minSeverity,
    this.quietEnabled,
    this.quietStart,
    this.quietEnd,
    this.timezone,
  });

  final bool? enabled;
  final String? minSeverity;
  final bool? quietEnabled;
  final String? quietStart;
  final String? quietEnd;

  /// Empty follows the phone again.
  final String? timezone;

  Map<String, Object?> toJson() => {
    'enabled': ?enabled,
    'min_severity': ?minSeverity,
    if (quietEnabled != null || quietStart != null || quietEnd != null)
      'quiet_hours': {
        'enabled': ?quietEnabled,
        'start': ?quietStart,
        'end': ?quietEnd,
      },
    'timezone': ?timezone,
  };
}
