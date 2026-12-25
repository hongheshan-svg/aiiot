import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/i18n/formats.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_icons.dart';
import '../../../core/widgets/app_scaffold.dart';
import '../../../core/widgets/cards.dart';
import '../../../core/widgets/message_view.dart';
import '../devices_strings.dart';
import 'device_controllers.dart';

/// The version a toy runs and the one waiting for it. The app cannot start an
/// update yet; when it can, the button goes into the page's bottom bar.
class DeviceFirmwarePage extends ConsumerStatefulWidget {
  const DeviceFirmwarePage(this.deviceId, {super.key});

  final String deviceId;

  /// How often an update in progress is checked.
  static const pollInterval = Duration(seconds: 5);

  @override
  ConsumerState<DeviceFirmwarePage> createState() => _DeviceFirmwarePageState();
}

class _DeviceFirmwarePageState extends ConsumerState<DeviceFirmwarePage>
    with WidgetsBindingObserver {
  Timer? _timer;
  bool _foreground = true;
  bool _stale = false;

  String get _id => widget.deviceId;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    _foreground = state == AppLifecycleState.resumed;
    // No frame may be drawn in the background, so the timer is stopped here.
    if (_foreground) {
      // Whatever happened meanwhile is not on screen yet.
      unawaited(_refresh(quiet: true));
      setState(() {});
    } else {
      _timer?.cancel();
      _timer = null;
    }
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _timer?.cancel();
    super.dispose();
  }

  Future<void> _refresh({bool quiet = false}) async {
    try {
      await ref.read(firmwareProvider(_id).notifier).refresh();
      if (mounted && _stale) setState(() => _stale = false);
    } on ApiException catch (error) {
      if (!mounted) return;
      setState(() => _stale = true);
      if (!quiet) showError(context, error);
    }
  }

  /// Polls only while an update is under way and the page is being looked at.
  void _poll(DeviceFirmware? firmware) {
    final busy =
        _foreground &&
        firmware?.available != null &&
        (firmware?.upgradeStatus == FirmwareUpgradeStatus.pending ||
            firmware?.upgradeStatus == FirmwareUpgradeStatus.downloading);
    if (!busy) {
      _timer?.cancel();
      _timer = null;
    } else {
      _timer ??= Timer.periodic(
        DeviceFirmwarePage.pollInterval,
        (_) => unawaited(_refresh(quiet: true)),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final strings = DevicesStrings.of(context);
    final firmware = ref.watch(firmwareProvider(_id));
    _poll(firmware.value);
    return AppScaffold(
      header: SubPageBar(title: strings.firmwareTitle),
      body: switch (firmware) {
        AsyncValue(:final value?) => _content(value),
        AsyncValue(:final error?, isLoading: false) => ErrorView(
          message:
              error is ApiException && error.matches(ErrorCode.deviceNotFound)
              ? strings.detailNotFound
              : null,
          onRetry: () => ref.invalidate(firmwareProvider(_id)),
        ),
        _ => const LoadingView(),
      },
    );
  }

  Widget _content(DeviceFirmware firmware) {
    final strings = DevicesStrings.of(context);
    final formats = AppFormats.of(context);
    final current = firmware.currentVersion ?? '';
    final release = firmware.available;
    final notes = release?.releaseNotes ?? '';
    final (icon, tone, message) = switch ((release, firmware.upgradeStatus)) {
      (null, _) => (AppIcons.shield, IconTone.green, strings.firmwareLatest),
      (_, FirmwareUpgradeStatus.pending) => (
        AppIcons.clock,
        IconTone.orange,
        strings.firmwarePending,
      ),
      (_, FirmwareUpgradeStatus.downloading) => (
        AppIcons.clock,
        IconTone.orange,
        strings.firmwareDownloading,
      ),
      (_, FirmwareUpgradeStatus.succeeded) => (
        AppIcons.shield,
        IconTone.green,
        strings.firmwareSucceeded,
      ),
      (_, FirmwareUpgradeStatus.failed) => (
        AppIcons.alert,
        IconTone.orange,
        strings.firmwareFailed,
      ),
      (final offered?, _) => (
        AppIcons.sparkle,
        IconTone.blue,
        offered.force ? strings.firmwareForced : strings.firmwareAvailable,
      ),
    };
    return AppRefresh(
      onRefresh: _refresh,
      child: ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        padding: const EdgeInsets.only(
          top: AppSpacing.m,
          bottom: AppSpacing.xxl,
        ),
        children: [
          if (_stale) RetryBanner(onTap: () => unawaited(_refresh())),
          if (current.isEmpty && release == null)
            MessageView(icon: AppIcons.chip, message: strings.firmwareNone)
          else ...[
            AppCard(
              child: Semantics(
                liveRegion: true,
                child: Row(
                  children: [
                    IconCircle(icon, tone: tone, size: AppSizes.cardCircle),
                    const SizedBox(width: AppSpacing.m),
                    Expanded(child: Text(message, style: context.text.regular)),
                  ],
                ),
              ),
            ),
            const SizedBox(height: AppSpacing.cardGap),
            GroupCard(
              dividerIndent: AppSpacing.ml,
              children: [
                ListRow(
                  title: strings.currentVersion,
                  value: current.isEmpty ? strings.unknownValue : current,
                ),
                if (release != null) ...[
                  ListRow(title: strings.newVersion, value: release.version),
                  ListRow(
                    title: strings.size,
                    value: strings.megabytes(
                      formats.number(
                        (release.size / (1024 * 1024) * 10).round() / 10,
                      ),
                    ),
                  ),
                ],
              ],
            ),
            if (notes.isNotEmpty) ...[
              const SizedBox(height: AppSpacing.cardGap),
              AppCard(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Text(strings.releaseNotes, style: context.text.row),
                    const SizedBox(height: AppSpacing.xxs),
                    Text(notes, style: context.text.regular),
                  ],
                ),
              ),
            ],
          ],
        ],
      ),
    );
  }
}
