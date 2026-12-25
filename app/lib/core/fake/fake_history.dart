// Made-up readings: a slow wave around the current value, with a stretch
// without data, so that gaps show.

import 'dart:math';

import '../api/generated/app_api.dart';

/// Nothing was recorded from this long ago to [_gapEnd] ago.
const _gapStart = Duration(hours: 9);
const _gapEnd = Duration(hours: 6);

/// How often the fake records.
const _interval = Duration(seconds: 30);

History fakeHistory({
  required String property,
  required num around,
  required bool boolean,
  required DateTime from,
  required DateTime to,
  required DateTime now,
  int? width,
  int limit = 500,
}) {
  double? sample(DateTime at) {
    final ago = now.difference(at);
    if (ago > _gapEnd && ago < _gapStart) return null;
    final phase =
        at.millisecondsSinceEpoch / const Duration(hours: 5).inMilliseconds;
    if (boolean) return sin(phase * 2 * pi) > -0.3 ? 1 : 0;
    final wave = sin(phase * 2 * pi) * 0.04 + sin(phase * 17) * 0.01;
    return double.parse((around * (1 + wave)).toStringAsFixed(2));
  }

  final points = <HistoryPoint>[];
  final buckets = <HistoryBucket>[];
  var truncated = false;
  if (width == null) {
    for (var at = from; at.isBefore(to); at = at.add(_interval)) {
      final value = sample(at);
      if (value != null) {
        points.add(HistoryPoint(at: at, value: value, quality: 'good'));
      }
    }
    if (points.length > limit) {
      truncated = true;
      points.removeRange(0, points.length - limit);
    }
  } else {
    final step = Duration(seconds: width);
    for (var start = from; start.isBefore(to); start = start.add(step)) {
      final values = [
        for (var i = 0; i < 6; i++) ?sample(start.add(step * (i / 6))),
      ];
      if (values.isEmpty) continue;
      buckets.add(
        HistoryBucket(
          start: start,
          count: values.length,
          bad: 0,
          min: values.reduce(min),
          max: values.reduce(max),
          avg: values.reduce((a, b) => a + b) / values.length,
          first: values.first,
          last: values.last,
        ),
      );
    }
  }
  return History(
    property: property,
    from: from,
    to: to,
    widthSeconds: width ?? 0,
    points: points,
    buckets: buckets,
    truncated: truncated,
  );
}
