// The photo-learning device's data. Its backend does not exist: there is a fake
// implementation only, and the module is registered only with the fake backend.

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/config/app_config.dart';
import '../../core/fake/fake_products.dart';
import '../../core/widgets/app_icons.dart';

/// Something the device recognised from a photo.
class RecognisedThing {
  const RecognisedThing({
    required this.name,
    required this.icon,
    required this.firstAt,
    required this.times,
  });

  /// By language code.
  final Map<String, String> name;
  final AppIcons icon;
  final DateTime firstAt;
  final int times;
}

/// What one day of using the device came to.
class LearningDay {
  const LearningDay({
    required this.day,
    required this.photos,
    required this.newThings,
    required this.minutes,
  });

  final DateTime day;
  final int photos;
  final int newThings;
  final int minutes;
}

abstract interface class LearningRepository {
  /// Newest first.
  Future<List<RecognisedThing>> collection(String deviceId);

  /// Newest first; days without use are left out.
  Future<List<LearningDay>> record(String deviceId);
}

/// Made-up data for the sample device.
class FakeLearningRepository implements LearningRepository {
  const FakeLearningRepository({this.now = DateTime.now});

  final DateTime Function() now;

  @override
  Future<List<RecognisedThing>> collection(String deviceId) async {
    if (deviceId != FakeProducts.cameraId) return const [];
    RecognisedThing thing(
      String zh,
      String en,
      AppIcons icon,
      int hoursAgo,
      int times,
    ) => RecognisedThing(
      name: {'zh': zh, 'en': en},
      icon: icon,
      firstAt: now().toUtc().subtract(Duration(hours: hoursAgo)),
      times: times,
    );
    return [
      thing('台灯', 'Desk lamp', AppIcons.bulb, 3, 2),
      thing('闹钟', 'Alarm clock', AppIcons.clock, 5, 1),
      thing('太阳', 'Sun', AppIcons.sun, 27, 4),
      thing('月亮', 'Moon', AppIcons.moon, 30, 3),
      thing('书', 'Book', AppIcons.file, 52, 6),
    ];
  }

  @override
  Future<List<LearningDay>> record(String deviceId) async {
    if (deviceId != FakeProducts.cameraId) return const [];
    final today = now().toUtc();
    LearningDay day(int ago, int photos, int newThings, int minutes) =>
        LearningDay(
          day: today.subtract(Duration(days: ago)),
          photos: photos,
          newThings: newThings,
          minutes: minutes,
        );
    return [day(0, 6, 2, 14), day(1, 9, 2, 22), day(2, 4, 1, 9)];
  }
}

/// Only the fake backend has this data; the module is not registered otherwise.
final learningRepositoryProvider = Provider<LearningRepository>((ref) {
  if (!ref.watch(appConfigProvider).isFake) {
    throw StateError('There is no backend for learning data');
  }
  return const FakeLearningRepository();
});
