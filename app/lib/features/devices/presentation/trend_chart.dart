// A line chart of the history of one property. Drawn here: it needs gaps, a
// range band and two axis labels, and no chart package.

import 'dart:math';

import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/theme/tokens.dart';

/// One value in time, with the range of the values it stands for.
class TrendSample {
  const TrendSample(this.at, this.value, {double? low, double? high})
    : low = low ?? value,
      high = high ?? value;

  final DateTime at;
  final double value;
  final double low;
  final double high;
}

/// Unbroken stretches of samples: a time without data, or a failed reading,
/// starts another one.
List<List<TrendSample>> trendRuns(History history) {
  final runs = <List<TrendSample>>[[]];
  void cut() {
    if (runs.last.isNotEmpty) runs.add([]);
  }

  if (history.widthSeconds > 0) {
    final width = Duration(seconds: history.widthSeconds);
    for (final bucket in history.buckets) {
      final avg = bucket.avg;
      if (avg == null) {
        cut();
        continue;
      }
      final last = runs.last.lastOrNull;
      if (last != null && bucket.start.difference(last.at) > width * 1.5) cut();
      runs.last.add(
        TrendSample(
          bucket.start,
          avg.toDouble(),
          low: bucket.min?.toDouble(),
          high: bucket.max?.toDouble(),
        ),
      );
    }
  } else {
    final points = history.points;
    final steps = [
      for (var i = 1; i < points.length; i++)
        points[i].at.difference(points[i - 1].at).inMilliseconds,
    ]..sort();
    // Longer than three usual steps without a sample is a gap.
    final usual = steps.isEmpty ? 0 : steps[steps.length ~/ 2];
    for (final point in points) {
      final value = point.value;
      if (value is! num) {
        cut();
        continue;
      }
      final last = runs.last.lastOrNull;
      if (last != null &&
          usual > 0 &&
          point.at.difference(last.at).inMilliseconds > usual * 3) {
        cut();
      }
      runs.last.add(TrendSample(point.at, value.toDouble()));
    }
  }
  return [
    for (final run in runs)
      if (run.isNotEmpty) run,
  ];
}

class TrendChart extends StatelessWidget {
  const TrendChart({
    required this.runs,
    required this.from,
    required this.to,
    required this.format,
    required this.fromLabel,
    required this.toLabel,
    required this.semanticLabel,
    super.key,
  });

  final List<List<TrendSample>> runs;
  final DateTime from;
  final DateTime to;
  final String Function(num value) format;
  final String fromLabel;
  final String toLabel;

  /// Says what the line shows, for screen readers.
  final String semanticLabel;

  @override
  Widget build(BuildContext context) {
    final samples = runs.expand((run) => run);
    var low = samples.map((s) => s.low).reduce(min);
    var high = samples.map((s) => s.high).reduce(max);
    if (high - low < 1e-9) (low, high) = (low - 1, high + 1);
    final small = context.text.tiny;
    return Semantics(
      label: semanticLabel,
      image: true,
      excludeSemantics: true,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(format(high), style: small),
          const SizedBox(height: AppSpacing.xxs),
          SizedBox(
            height: 180,
            child: CustomPaint(
              painter: _TrendPainter(
                runs: runs,
                from: from,
                to: to,
                low: low,
                high: high,
                line: context.colors.primary,
                grid: context.colors.hairline,
              ),
            ),
          ),
          const SizedBox(height: AppSpacing.xxs),
          Text(format(low), style: small),
          Row(
            children: [
              Expanded(child: Text(fromLabel, style: small)),
              Text(toLabel, style: small),
            ],
          ),
        ],
      ),
    );
  }
}

class _TrendPainter extends CustomPainter {
  _TrendPainter({
    required this.runs,
    required this.from,
    required this.to,
    required this.low,
    required this.high,
    required this.line,
    required this.grid,
  });

  final List<List<TrendSample>> runs;
  final DateTime from;
  final DateTime to;
  final double low;
  final double high;
  final Color line;
  final Color grid;

  @override
  void paint(Canvas canvas, Size size) {
    final span = max(1, to.difference(from).inMilliseconds);
    double x(DateTime at) =>
        (at.difference(from).inMilliseconds / span).clamp(0, 1) * size.width;
    double y(double value) =>
        size.height - (value - low) / (high - low) * size.height;
    final gridPaint = Paint()
      ..color = grid
      ..strokeWidth = 1;
    for (var i = 0; i <= 4; i++) {
      final at = size.height * i / 4;
      canvas.drawLine(Offset(0, at), Offset(size.width, at), gridPaint);
    }
    final stroke = Paint()
      ..color = line
      ..style = PaintingStyle.stroke
      ..strokeWidth = 2
      ..strokeJoin = StrokeJoin.round
      ..strokeCap = StrokeCap.round;
    final band = Paint()..color = line.withValues(alpha: 0.14);
    for (final run in runs) {
      if (run.length == 1) {
        canvas.drawCircle(
          Offset(x(run.first.at), y(run.first.value)),
          2.5,
          Paint()..color = line,
        );
        continue;
      }
      final area = Path()..moveTo(x(run.first.at), y(run.first.high));
      for (final sample in run.skip(1)) {
        area.lineTo(x(sample.at), y(sample.high));
      }
      for (final sample in run.reversed) {
        area.lineTo(x(sample.at), y(sample.low));
      }
      canvas.drawPath(area..close(), band);
      final path = Path()..moveTo(x(run.first.at), y(run.first.value));
      for (final sample in run.skip(1)) {
        path.lineTo(x(sample.at), y(sample.value));
      }
      canvas.drawPath(path, stroke);
    }
  }

  @override
  bool shouldRepaint(_TrendPainter old) =>
      old.runs != runs || old.line != line || old.from != from;
}
