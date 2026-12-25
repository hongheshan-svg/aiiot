import 'dart:math';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/i18n/formats.dart';
import '../../../core/modules/property_rows.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_icons.dart';
import '../../../core/widgets/app_scaffold.dart';
import '../../../core/widgets/cards.dart';
import '../../../core/widgets/controls.dart';
import '../../../core/widgets/message_view.dart';
import '../data/devices_repository_provider.dart';
import '../devices_strings.dart';
import 'device_controllers.dart';
import 'device_words.dart';
import 'trend_chart.dart';

enum TrendRange {
  hour(Duration(hours: 1), null),
  day(Duration(days: 1), 900),
  week(Duration(days: 7), 3600),
  month(Duration(days: 30), 14400);

  const TrendRange(this.length, this.width);

  final Duration length;

  /// Seconds of one bucket; null asks for the samples themselves.
  final int? width;
}

typedef HistoryQuery = ({String device, String property, TrendRange range});

/// A history and the range asked for, which the server may have shortened.
typedef ShownHistory = ({History history, DateTime askedFrom});

final historyProvider = FutureProvider.autoDispose
    .family<ShownHistory, HistoryQuery>((ref, query) async {
      final from = DateTime.now().toUtc().subtract(query.range.length);
      final history = await ref
          .watch(devicesRepositoryProvider)
          .history(
            query.device,
            property: query.property,
            from: from,
            width: query.range.width,
          );
      return (history: history, askedFrom: from);
    });

/// Why a history starts later than asked, or holds less than the range.
enum RangeNote {
  none,

  /// Nothing from before the user had access is given.
  since,

  /// The summary covers only the newest samples, from `history.from` on.
  summarised,

  /// Only the newest points are given.
  newest,
}

RangeNote rangeNote(ShownHistory shown, {required bool summary}) {
  final (:history, :askedFrom) = shown;
  if (history.truncated) {
    return summary ? RangeNote.summarised : RangeNote.newest;
  }
  return history.from.difference(askedFrom) > const Duration(minutes: 1)
      ? RangeNote.since
      : RangeNote.none;
}

/// The properties of [device] that have a trend: the numbers and switches of the
/// sections that offer one.
List<ThingProperty> trendProperties(DeviceDetail device) {
  final ids = {
    for (final section in device.display.sections ?? const <DisplaySection>[])
      if (section.trend) ...section.properties,
  };
  return [
    for (final property in device.properties)
      if (ids.contains(property.id) &&
          (property.type == ThingPropertyType.integer ||
              property.type == ThingPropertyType.decimal ||
              property.type == ThingPropertyType.boolean))
        property,
  ];
}

/// How one property changed over the last hour, day, week or month.
class TrendsPage extends ConsumerStatefulWidget {
  const TrendsPage(this.deviceId, {this.property, super.key});

  final String deviceId;

  /// The one shown first.
  final String? property;

  @override
  ConsumerState<TrendsPage> createState() => _TrendsPageState();
}

class _TrendsPageState extends ConsumerState<TrendsPage> {
  late String? _property = widget.property;
  TrendRange _range = TrendRange.day;

  @override
  Widget build(BuildContext context) {
    final strings = DevicesStrings.of(context);
    final device = ref.watch(deviceProvider(widget.deviceId));
    final words = deviceStrings(context, ref, device.value);
    return AppScaffold(
      header: SubPageBar(title: words.trends, subtitle: device.value?.name),
      body: switch (device) {
        AsyncValue(:final value?) => _content(value, strings),
        AsyncValue(error: _?, isLoading: false) => ErrorView(
          onRetry: () => ref.invalidate(deviceProvider(widget.deviceId)),
        ),
        _ => const LoadingView(),
      },
    );
  }

  Widget _content(DeviceDetail device, DevicesStrings strings) {
    final properties = trendProperties(device);
    if (properties.isEmpty) {
      return MessageView(icon: AppIcons.gauge, message: strings.trendNone);
    }
    final property =
        properties.where((p) => p.id == _property).firstOrNull ??
        properties.first;
    final query = (
      device: widget.deviceId,
      property: property.id,
      range: _range,
    );
    final history = ref.watch(historyProvider(query));
    return ListView(
      padding: const EdgeInsets.symmetric(vertical: AppSpacing.m),
      children: [
        SingleChildScrollView(
          scrollDirection: Axis.horizontal,
          padding: const EdgeInsets.symmetric(horizontal: AppSpacing.page),
          child: Row(
            spacing: AppSpacing.xs,
            children: [
              for (final p in properties)
                ChoiceChip(
                  key: ValueKey('trend.${p.id}'),
                  label: Text(p.name),
                  selected: p.id == property.id,
                  showCheckmark: false,
                  selectedColor: context.colors.primaryTint,
                  backgroundColor: context.colors.surface,
                  onSelected: (_) => setState(() => _property = p.id),
                ),
            ],
          ),
        ),
        const SizedBox(height: AppSpacing.m),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: AppSpacing.page),
          child: SegmentedControl<TrendRange>(
            segments: {
              TrendRange.hour: strings.rangeHour,
              TrendRange.day: strings.rangeDay,
              TrendRange.week: strings.rangeWeek,
              TrendRange.month: strings.rangeMonth,
            },
            selected: _range,
            onChanged: (range) => setState(() => _range = range),
          ),
        ),
        const SizedBox(height: AppSpacing.l),
        switch (history) {
          AsyncValue(:final value?, isLoading: false) => _chart(
            property,
            value,
          ),
          AsyncValue(error: _?, isLoading: false) => ErrorView(
            onRetry: () => ref.invalidate(historyProvider(query)),
          ),
          _ => const LoadingView(),
        },
      ],
    );
  }

  Widget _chart(ThingProperty property, ShownHistory shown) {
    final strings = DevicesStrings.of(context);
    final formats = AppFormats.of(context);
    final words = deviceStrings(
      context,
      ref,
      ref.watch(deviceProvider(widget.deviceId)).value,
    );
    final history = shown.history;
    final runs = trendRuns(history);
    final boolean = property.type == ThingPropertyType.boolean;
    String format(num value) => boolean
        ? (value >= 0.5 ? words.switchOn : words.switchOff)
        : formatAmount(context, property, (value * 100).round() / 100);
    final notes = [
      ?switch (rangeNote(shown, summary: _range.width != null)) {
        RangeNote.none => null,
        RangeNote.since => strings.trendSince(formats.dateTime(history.from)),
        RangeNote.summarised => strings.trendSummarised(
          formats.dateTime(history.from),
        ),
        RangeNote.newest => strings.trendTruncated(history.points.length),
      },
      if (history.buckets.fold(0, (sum, b) => sum + b.bad) +
              history.points.where((p) => p.quality == 'bad').length
          case final bad when bad > 0)
        strings.trendBad(bad),
      if (runs.length > 1) strings.trendGaps,
    ];
    if (runs.isEmpty) {
      return Column(
        children: [
          MessageView(icon: AppIcons.gauge, message: strings.trendEmpty),
          for (final note in notes) Text(note, style: context.text.small),
        ],
      );
    }
    final samples = runs.expand((run) => run).toList();
    final latest = format(samples.last.value);
    final lowest = format(samples.map((s) => s.low).reduce(min));
    final highest = format(samples.map((s) => s.high).reduce(max));
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        AppCard(
          child: TrendChart(
            runs: runs,
            from: history.from,
            to: history.to,
            format: format,
            fromLabel: formats.dateTime(history.from),
            toLabel: formats.dateTime(history.to),
            semanticLabel: strings.trendSummary(
              property.name,
              latest,
              lowest,
              highest,
            ),
          ),
        ),
        for (final note in notes)
          Padding(
            padding: const EdgeInsets.fromLTRB(
              AppSpacing.note,
              AppSpacing.m,
              AppSpacing.note,
              0,
            ),
            child: Text(note, style: context.text.small),
          ),
        const SizedBox(height: AppSpacing.l),
        if (!boolean)
          GroupCard(
            dividerIndent: AppSpacing.ml,
            children: [
              ListRow(title: strings.latest, value: latest),
              ListRow(title: strings.lowest, value: lowest),
              ListRow(title: strings.highest, value: highest),
            ],
          ),
      ],
    );
  }
}
