import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_timezone/flutter_timezone.dart';

/// IANA time zone names, which Dart alone does not give.
abstract interface class TimeZones {
  /// The phone's.
  Future<String> current();

  /// Those the user can fix pushes to, sorted.
  Future<List<String>> all();
}

class PlatformTimeZones implements TimeZones {
  const PlatformTimeZones();

  @override
  Future<String> current() async {
    try {
      return (await FlutterTimezone.getLocalTimezone()).identifier;
    } catch (error) {
      debugPrint('No time zone from the system: ${error.runtimeType}');
      return offsetZone(DateTime.now().timeZoneOffset);
    }
  }

  @override
  Future<List<String>> all() async {
    try {
      return [
        for (final zone in await FlutterTimezone.getAvailableTimezones())
          zone.identifier,
      ]..sort();
    } catch (error) {
      debugPrint('No time zones from the system: ${error.runtimeType}');
      return const [];
    }
  }
}

/// The zone of a whole-hour offset; `Etc/GMT` counts the other way round.
String offsetZone(Duration offset) {
  final hours = offset.inHours;
  if (hours == 0 || offset.inMinutes % 60 != 0) return 'UTC';
  return 'Etc/GMT${hours > 0 ? '-' : '+'}${hours.abs()}';
}

final timeZonesProvider = Provider<TimeZones>(
  (ref) => const PlatformTimeZones(),
);
