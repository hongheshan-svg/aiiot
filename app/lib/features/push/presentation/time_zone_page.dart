import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/push/push_models.dart';
import '../../../core/push/time_zones.dart';
import '../../../core/routing/app_paths.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_scaffold.dart';
import '../../../core/widgets/cards.dart';
import '../../../core/widgets/inputs.dart';
import '../../../core/widgets/message_view.dart';
import '../data/push_providers.dart';
import '../push_strings.dart';

final _zonesProvider = FutureProvider.autoDispose(
  (ref) => ref.watch(timeZonesProvider).all(),
);

/// Which time zone the quiet hours are in: the phone's, or a fixed one.
class TimeZonePage extends ConsumerStatefulWidget {
  const TimeZonePage({super.key});

  @override
  ConsumerState<TimeZonePage> createState() => _TimeZonePageState();
}

class _TimeZonePageState extends ConsumerState<TimeZonePage> {
  final _query = TextEditingController();

  @override
  void dispose() {
    _query.dispose();
    super.dispose();
  }

  Future<void> _choose(String zone) async {
    final controller = ref.read(pushPreferencesProvider.notifier);
    try {
      await controller.change(PushPreferencesPatch(timezone: zone));
    } on ApiException catch (error) {
      if (mounted) showError(context, error);
      return;
    }
    if (mounted) context.go(AppPaths.notifications);
  }

  @override
  Widget build(BuildContext context) {
    final strings = PushStrings.of(context);
    final chosen = ref.watch(pushPreferencesProvider).value?.timezone;
    final zones = ref.watch(_zonesProvider).value;
    final query = _query.text.trim().toLowerCase().replaceAll(' ', '_');
    final shown = [
      for (final zone in zones ?? const <String>[])
        if (zone.toLowerCase().contains(query)) zone,
    ];

    Widget row(String title, String zone, {required bool selected}) => ListRow(
      key: ValueKey('push.zone.$zone'),
      title: title,
      selected: selected,
      onTap: () => unawaited(_choose(zone)),
    );

    return AppScaffold(
      header: SubPageBar(title: strings.timeZone),
      body: Column(
        children: [
          LabeledField(
            key: const Key('push.zone.search'),
            label: strings.searchTimeZone,
            controller: _query,
            onChanged: (_) => setState(() {}),
          ),
          const SizedBox(height: AppSpacing.m),
          Expanded(
            child: zones == null
                ? const LoadingView()
                : ListView.builder(
                    padding: const EdgeInsets.only(bottom: AppSpacing.xxl),
                    itemCount: shown.length + 1,
                    itemBuilder: (context, index) => index == 0
                        ? Column(
                            crossAxisAlignment: CrossAxisAlignment.stretch,
                            children: [
                              row(
                                strings.followPhone,
                                '',
                                selected: chosen == null,
                              ),
                              if (shown.isEmpty)
                                Padding(
                                  padding: const EdgeInsets.all(
                                    AppSpacing.note,
                                  ),
                                  child: Text(
                                    strings.noTimeZone,
                                    style: context.text.small,
                                  ),
                                ),
                            ],
                          )
                        : row(
                            shown[index - 1],
                            shown[index - 1],
                            selected: chosen == shown[index - 1],
                          ),
                  ),
          ),
        ],
      ),
    );
  }
}
