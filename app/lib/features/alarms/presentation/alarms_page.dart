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
  const AlarmsPage({this.deviceId, this.highlight, super.key});

  final String? deviceId;

  /// The alarm to point out, from a notification.
  final String? highlight;

  @override
  ConsumerState<AlarmsPage> createState() => _AlarmsPageState();
}

class _AlarmsPageState extends ConsumerState<AlarmsPage> {
  _Shown _shown = _Shown.active;

  /// Where the highlighted card is.
  final _highlighted = GlobalKey();

  /// How many pages of each list are searched for it.
  static const _searchPages = 5;

  @override
  void initState() {
    super.initState();
    _findLater();
  }

  @override
  void didUpdateWidget(AlarmsPage old) {
    super.didUpdateWidget(old);
    if (old.highlight != widget.highlight) _findLater();
  }

  void _findLater() {
    if (widget.highlight == null) return;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) unawaited(_find(widget.highlight!));
    });
  }

  /// Shows the list that has [id] and scrolls to it, or says it is gone.
  Future<void> _find(String id) async {
    for (final shown in _Shown.values) {
      final provider = alarmsProvider((
        device: widget.deviceId,
        active: shown == _Shown.active,
      ));
      final subscription = ref.listenManual(provider, (_, _) {});
      try {
        var paged = await ref.read(provider.future);
        for (var page = 1; mounted; page++) {
          if (paged.items.any((alarm) => alarm.id == id)) {
            setState(() => _shown = shown);
            WidgetsBinding.instance.addPostFrameCallback((_) {
              final context = _highlighted.currentContext;
              if (context != null) {
                unawaited(Scrollable.ensureVisible(context, alignment: 0.2));
              }
            });
            return;
          }
          if (!paged.hasMore || page >= _searchPages) break;
          await ref.read(provider.notifier).loadMore();
          paged = ref.read(provider).value ?? paged;
        }
      } on ApiException {
        // The page shows the failure.
        return;
      } finally {
        subscription.close();
      }
      if (!mounted) return;
    }
    if (mounted) showMessage(context, AlarmsStrings.of(context).gone);
  }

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
                  // All built, so that the highlighted one can be scrolled to.
                  scrollCacheExtent: widget.highlight == null
                      ? null
                      : const ScrollCacheExtent.pixels(100000),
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
                        key: alarm.id == widget.highlight ? _highlighted : null,
                        padding: const EdgeInsets.only(bottom: AppSpacing.m),
                        child: AlarmCard(
                          highlighted: alarm.id == widget.highlight,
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
              AsyncValue(:final error?, isLoading: false) => ErrorView(
                message:
                    error is ApiException &&
                        error.matches(ErrorCode.deviceNotFound)
                    ? strings.deviceGone
                    : null,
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
