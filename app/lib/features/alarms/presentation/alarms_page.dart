import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/routing/app_paths.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_icons.dart';
import '../../../core/widgets/app_scaffold.dart';
import '../../../core/widgets/controls.dart';
import '../../../core/widgets/message_view.dart';
import '../../devices/presentation/device_controllers.dart';
import '../alarms_strings.dart';
import 'alarm_card.dart';
import 'alarms_controller.dart';

enum _Shown { active, past }

/// Alarms of all devices, or of one and what is behind it.
class AlarmsPage extends ConsumerStatefulWidget {
  const AlarmsPage({this.deviceId, super.key});

  final String? deviceId;

  @override
  ConsumerState<AlarmsPage> createState() => _AlarmsPageState();
}

class _AlarmsPageState extends ConsumerState<AlarmsPage> {
  _Shown _shown = _Shown.active;

  AlarmFilter get _filter =>
      (device: widget.deviceId, active: _shown == _Shown.active);

  Future<void> _refresh() async {
    try {
      await ref.read(alarmsProvider(_filter).notifier).refresh();
    } on ApiException catch (error) {
      if (mounted) showError(context, error);
    }
  }

  @override
  Widget build(BuildContext context) {
    final strings = AlarmsStrings.of(context);
    final alarms = ref.watch(alarmsProvider(_filter));
    final deviceId = widget.deviceId;
    final device = deviceId == null
        ? null
        : ref.watch(deviceProvider(deviceId)).value;
    return AppScaffold(
      header: SubPageBar(title: strings.title, subtitle: device?.name),
      body: Column(
        children: [
          Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: AppSpacing.page,
              vertical: AppSpacing.xs,
            ),
            child: SegmentedControl<_Shown>(
              segments: {
                _Shown.active: strings.active,
                _Shown.past: strings.past,
              },
              selected: _shown,
              onChanged: (shown) => setState(() => _shown = shown),
            ),
          ),
          Expanded(
            child: switch (alarms) {
              AsyncValue(:final value?) => AppRefresh(
                onRefresh: _refresh,
                onLoadMore: ref.read(alarmsProvider(_filter).notifier).loadMore,
                child: ListView(
                  physics: const AlwaysScrollableScrollPhysics(),
                  padding: const EdgeInsets.only(
                    top: AppSpacing.xs,
                    bottom: AppSpacing.xxl,
                  ),
                  children: [
                    if (value.items.isEmpty) ...[
                      MessageView(
                        icon: AppIcons.shield,
                        message: _shown == _Shown.active
                            ? strings.noActive
                            : strings.noPast,
                      ),
                      Padding(
                        padding: const EdgeInsets.symmetric(
                          horizontal: AppSpacing.note,
                        ),
                        child: Text(
                          strings.sinceAccess,
                          style: context.text.small,
                          textAlign: TextAlign.center,
                        ),
                      ),
                    ],
                    for (final alarm in value.items)
                      Padding(
                        padding: const EdgeInsets.only(bottom: AppSpacing.m),
                        child: AlarmCard(
                          alarm: alarm,
                          filter: _filter,
                          // The contract gives no role with an alarm: known
                          // only for the device the page is about.
                          canAcknowledge:
                              device?.bindingRole != BindingRole.member,
                          onOpen: alarm.deviceId == deviceId
                              ? null
                              : () => unawaited(
                                  context.push<void>(
                                    AppPaths.device(alarm.deviceId),
                                  ),
                                ),
                        ),
                      ),
                    LoadMoreFooter(
                      loading: value.loadingMore,
                      hasMore: value.hasMore,
                      onLoadMore: () => unawaited(
                        ref.read(alarmsProvider(_filter).notifier).loadMore(),
                      ),
                    ),
                  ],
                ),
              ),
              AsyncValue(error: _?, isLoading: false) => ErrorView(
                onRetry: () => ref.invalidate(alarmsProvider(_filter)),
              ),
              _ => const LoadingView(),
            },
          ),
        ],
      ),
    );
  }
}
