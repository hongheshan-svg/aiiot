import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/i18n/core_strings.dart';
import '../../../core/i18n/formats.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_icons.dart';
import '../../../core/widgets/app_scaffold.dart';
import '../../../core/widgets/buttons.dart';
import '../../../core/widgets/cards.dart';
import '../../../core/widgets/message_view.dart';
import '../../../core/widgets/overlays.dart';
import 'device_controllers.dart';
import 'device_words.dart';

/// The version a toy runs, the one waiting for it, and the button installing
/// it.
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
  bool _upgrading = false;

  /// What a server that cannot report firmware answers.
  static const _unavailable = 'firmware.unavailable';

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

  Future<void> _upgrade() async {
    final strings = deviceStrings(
      context,
      ref,
      ref.read(deviceProvider(_id)).value,
    );
    final uncertain = CoreStrings.of(context).resultUncertain;
    final confirmed = await showConfirmDialog(
      context,
      title: strings.upgradeTitle,
      message: strings.upgradeMessage,
      confirmLabel: strings.upgrade,
    );
    if (!confirmed || !mounted || _upgrading) return;
    setState(() => _upgrading = true);
    try {
      await ref.read(firmwareProvider(_id).notifier).upgrade();
    } on ApiException catch (error) {
      if (mounted) {
        error.outcomeUnknown
            ? showMessage(context, uncertain)
            : showError(context, error);
        await _refresh(quiet: true);
      }
    }
    if (mounted) setState(() => _upgrading = false);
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
    final firmware = ref.watch(firmwareProvider(_id));
    final device = ref.watch(deviceProvider(_id)).value;
    final strings = deviceStrings(context, ref, device);
    _poll(firmware.value);
    final value = firmware.value;
    final status = value?.upgradeStatus;
    final release = value?.available;
    // A forced update installs itself.
    final offered =
        release != null &&
        !release.force &&
        (status == null || status == FirmwareUpgradeStatus.failed) &&
        device?.bindingRole == BindingRole.owner;
    return AppScaffold(
      header: SubPageBar(title: strings.firmwareTitle),
      body: switch (firmware) {
        AsyncValue(:final value?) => _content(value),
        // A server without firmware updates has nothing more to say about them.
        AsyncValue(error: ApiException(code: _unavailable), isLoading: false) =>
          _reported(device?.firmwareVersion),
        AsyncValue(:final error?, isLoading: false) => ErrorView(
          message:
              error is ApiException && error.matches(ErrorCode.deviceNotFound)
              ? strings.detailNotFound
              : null,
          onRetry: () => ref.invalidate(firmwareProvider(_id)),
        ),
        _ => const LoadingView(),
      },
      bottom: !offered
          ? null
          : Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                if (!device!.online) ...[
                  Text(
                    strings.upgradeOffline,
                    style: context.text.small,
                    textAlign: TextAlign.center,
                  ),
                  const SizedBox(height: AppSpacing.xs),
                ],
                AppButton(
                  label: status == null
                      ? strings.upgrade
                      : CoreStrings.of(context).retry,
                  busy: _upgrading,
                  onPressed: () => unawaited(_upgrade()),
                ),
              ],
            ),
    );
  }

  /// What the toy itself said it runs, when that is all there is to know.
  Widget _reported(String? version) {
    final strings = deviceStrings(
      context,
      ref,
      ref.watch(deviceProvider(_id)).value,
    );
    if (version == null || version.isEmpty) {
      return MessageView(icon: AppIcons.chip, message: strings.firmwareNone);
    }
    return ListView(
      padding: const EdgeInsets.only(top: AppSpacing.m),
      children: [
        GroupCard(
          dividerIndent: AppSpacing.ml,
          children: [ListRow(title: strings.currentVersion, value: version)],
        ),
      ],
    );
  }

  Widget _content(DeviceFirmware firmware) {
    final strings = deviceStrings(
      context,
      ref,
      ref.watch(deviceProvider(_id)).value,
    );
    final formats = AppFormats.of(context);
    final current = firmware.currentVersion ?? '';
    final release = firmware.available;
    final member =
        ref.watch(deviceProvider(_id)).value?.bindingRole == BindingRole.member;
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
        offered.force
            ? strings.firmwareForced
            : member
            ? strings.firmwareOwnerUpgrades
            : strings.firmwareAvailable,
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
