import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/brand/brand_config.dart';
import '../../../core/brand/brand_controller.dart';
import '../../../core/i18n/core_strings.dart';
import '../../../core/routing/app_paths.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_icons.dart';
import '../../../core/widgets/app_scaffold.dart';
import '../../../core/widgets/cards.dart';
import '../../../core/widgets/legal_links.dart';
import '../../../core/widgets/message_view.dart';
import '../../../core/widgets/overlays.dart';
import '../../../core/widgets/refresh_on_return.dart';
import '../devices_paths.dart';
import '../devices_strings.dart';
import 'device_controllers.dart';
import 'device_orb.dart';
import 'property_rows.dart';

/// One toy: its state, what can be adjusted, and the pages about it.
class DeviceDetailPage extends ConsumerStatefulWidget {
  const DeviceDetailPage(this.deviceId, {super.key});

  final String deviceId;

  @override
  ConsumerState<DeviceDetailPage> createState() => _DeviceDetailPageState();
}

class _DeviceDetailPageState extends ConsumerState<DeviceDetailPage> {
  /// How long after a change the toy's answer is looked for.
  static const _followInterval = Duration(seconds: 3);
  static const _followTimes = 10;

  /// The values being sent, shown until the answer is in.
  final Map<String, Object> _sending = {};

  /// Values the toy did not take, until the property changes again.
  final Map<String, Object> _refused = {};

  Timer? _follow;
  int _followed = 0;

  /// What is shown is from before a reload that failed.
  bool _stale = false;

  String get _id => widget.deviceId;

  @override
  void dispose() {
    _follow?.cancel();
    super.dispose();
  }

  Future<void> _refresh({bool quiet = false}) async {
    try {
      ref.invalidate(agentVoiceProvider);
      await Future.wait([
        ref.read(deviceProvider(_id).notifier).refresh(),
        ref.read(shadowProvider(_id).notifier).refresh(),
        // Only adds a word to one row, which has the version to fall back on:
        // its failure does not make the page stale.
        ref
            .read(firmwareProvider(_id).notifier)
            .refresh()
            .onError<ApiException>((_, _) {}),
      ]);
      if (mounted) setState(() => _stale = false);
    } on ApiException catch (error) {
      if (!mounted) return;
      setState(() => _stale = true);
      if (!quiet) showError(context, error);
    }
  }

  Future<void> _set(String property, Object value) async {
    final overlay = Overlay.of(context, rootOverlay: true);
    final uncertain = CoreStrings.of(context).resultUncertain;
    final shadow = ref.read(shadowProvider(_id).notifier);
    setState(() {
      _sending[property] = value;
      _refused.remove(property);
    });
    _followed = 0;
    try {
      await shadow.set(property, value);
      if (mounted) {
        final answer = ref.read(shadowProvider(_id)).value;
        // Given up, or neither on its way nor there: the toy did not take it.
        if (answer != null &&
            !answer.desired.containsKey(property) &&
            (answer.failed?.containsKey(property) == true ||
                answer.reported[property] != value)) {
          _notApplied(property, value);
        }
      }
    } on ApiException catch (error) {
      if (mounted) {
        final unsure =
            error.code == ApiException.timeout ||
            error.code == ApiException.network;
        unsure ? showMessageOn(overlay, uncertain) : showError(context, error);
        // Show what the server has, not what was asked for.
        await _refresh(quiet: true);
      }
    } finally {
      if (mounted) setState(() => _sending.remove(property));
    }
  }

  void _notApplied(String property, Object value) {
    setState(() => _refused[property] = value);
    showMessage(
      context,
      _reason(ref.read(shadowProvider(_id)).value, property),
    );
  }

  /// Why [property] was not applied, as far as the server says.
  String _reason(DeviceShadow? shadow, String property) {
    final strings = DevicesStrings.of(context);
    final code = shadow?.failed?[property]?.code;
    return code == null ? strings.notApplied : strings.failure(code);
  }

  /// A value that was on its way and is gone without the toy reporting it.
  void _onShadow(
    AsyncValue<DeviceShadow>? previous,
    AsyncValue<DeviceShadow> next,
  ) {
    final before = previous?.value;
    final now = next.value;
    if (now == null) return;
    _refused.removeWhere(
      (key, value) =>
          now.reported[key] == value || now.desired.containsKey(key),
    );
    for (final MapEntry(:key, :value)
        in before?.desired.entries ?? const <MapEntry<String, Object?>>[]) {
      if (value != null &&
          !_sending.containsKey(key) &&
          !now.desired.containsKey(key) &&
          (now.failed?.containsKey(key) == true ||
              now.reported[key] != value)) {
        _notApplied(key, value);
      }
    }
  }

  /// Looks again for a while when something is still to come from an online toy:
  /// a value on its way, or the first report after it connected.
  void _followUp(DeviceShadow? shadow, {required bool awake}) {
    final waiting =
        awake &&
        shadow != null &&
        (shadow.desired.isNotEmpty || shadow.reported.isEmpty);
    if (!waiting) {
      _follow?.cancel();
      _follow = null;
    } else if (_follow == null && _followed < _followTimes) {
      _follow = Timer.periodic(_followInterval, (timer) {
        if (++_followed >= _followTimes) {
          timer.cancel();
          _follow = null;
        }
        unawaited(
          ref
              .read(shadowProvider(_id).notifier)
              .refresh()
              .onError<ApiException>((_, _) {}),
        );
      });
    }
  }

  void _more() {
    final strings = DevicesStrings.of(context);
    final router = GoRouter.of(context);
    unawaited(
      showAppSheet<void>(
        context,
        title: strings.more,
        builder: (context) => ListRow(
          key: const Key('detail.deviceInfo'),
          title: strings.deviceInfo,
          icon: AppIcons.info,
          tone: IconTone.gray,
          onTap: () {
            Navigator.of(context).pop();
            router.go(DevicesPaths.info(_id));
          },
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final strings = DevicesStrings.of(context);
    final device = ref.watch(deviceProvider(_id));
    final shadow = ref.watch(shadowProvider(_id));
    // An error replaces the content; a reload keeps it.
    final detail = device.hasError ? null : device.value;
    final awake =
        detail != null && detail.online && detail.status == DeviceStatus.active;
    ref.listen(shadowProvider(_id), _onShadow);
    _followUp(shadow.value, awake: awake);
    return RefreshOnReturn(
      path: AppPaths.device(_id),
      onReturn: () {
        if (detail != null) unawaited(_refresh(quiet: true));
      },
      child: AppScaffold(
        halo: detail == null || awake ? AppHalo.violet : AppHalo.off,
        header: SubPageBar(
          title: detail?.name ?? strings.detailTitle,
          subtitle: detail == null ? null : _subtitle(detail, shadow.value),
          onMore: detail == null ? null : _more,
        ),
        body: switch (device) {
          AsyncValue(:final error?, isLoading: false) => ErrorView(
            message:
                error is ApiException && error.matches(ErrorCode.deviceNotFound)
                ? strings.detailNotFound
                : null,
            onRetry: () => ref.invalidate(deviceProvider(_id)),
          ),
          _ when detail != null => _content(detail, shadow, awake: awake),
          _ => const LoadingView(),
        },
      ),
    );
  }

  String _status(DeviceDetail device) {
    final strings = DevicesStrings.of(context);
    return device.status == DeviceStatus.disabled
        ? strings.disabled
        : device.status == DeviceStatus.inactive
        ? strings.inactive
        : device.online
        ? strings.online
        : strings.offline;
  }

  String _subtitle(DeviceDetail device, DeviceShadow? shadow) {
    final battery = shadow?.reported['battery'];
    final property = device.properties
        .where((property) => property.id == 'battery')
        .firstOrNull;
    return [
      _status(device),
      if (property != null && battery is num)
        DevicesStrings.of(context)
            .battery(formatAmount(context, property, battery)),
    ].join(' · ');
  }

  Widget _content(
    DeviceDetail device,
    AsyncValue<DeviceShadow> shadow, {
    required bool awake,
  }) {
    final strings = DevicesStrings.of(context);
    final text = context.text;
    final lastSeen = device.lastSeenAt;
    final disabled = device.status == DeviceStatus.disabled;
    final volume = [
      for (final property in device.properties)
        if (property.id == 'volume') property,
    ];
    final others = [
      for (final property in device.properties)
        if (property.id != 'volume') property,
    ];

    Widget row(ThingProperty property) {
      final values = shadow.value;
      final desired = values?.desired[property.id];
      final sending = _sending[property.id];
      return PropertyRow(
        key: ValueKey('property.${property.id}'),
        property: property,
        value: sending ?? desired ?? values?.reported[property.id],
        note: sending != null
            ? strings.sending
            : desired != null
            ? (device.online ? strings.waitingToConfirm : strings.appliesLater)
            : values?.failed?.containsKey(property.id) == true ||
                  _refused.containsKey(property.id)
            ? _reason(values, property.id)
            : null,
        onChanged: disabled || values == null || sending != null
            ? null
            : (value) => unawaited(_set(property.id, value)),
      );
    }

    return AppRefresh(
      onRefresh: _refresh,
      child: ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        padding: const EdgeInsets.only(bottom: AppSpacing.xxl),
        children: [
          if (_stale || (shadow.hasError && !shadow.hasValue))
            RetryBanner(onTap: () => unawaited(_refresh())),
          const SizedBox(height: AppSpacing.l),
          DeviceOrb(awake: awake),
          const SizedBox(height: AppSpacing.m),
          Semantics(
            liveRegion: true,
            child: Text(
              _status(device),
              style: text.section,
              textAlign: TextAlign.center,
            ),
          ),
          if (!device.online && lastSeen != null)
            Text(
              strings.lastSeen(relativeTime(context, lastSeen)),
              style: text.body,
              textAlign: TextAlign.center,
            ),
          const SizedBox(height: AppSpacing.xxs),
          const AiNotice(),
          if (disabled) _Note(strings.disabledNote),
          if (device.bindingRole != BindingRole.owner) _Note(strings.ownerOnly),
          const SizedBox(height: AppSpacing.l),
          GroupCard(
            children: [
              for (final property in volume) row(property),
              ListRow(
                key: const Key('detail.conversations'),
                title: strings.conversations,
                icon: AppIcons.chat,
                tone: IconTone.purple,
                onTap: () => context.go(AppPaths.deviceSessions(_id)),
              ),
              _CharacterRow(device),
              if (ref.watch(brandProvider).has(BrandFeature.voiceprint))
                ListRow(
                  key: const Key('detail.voiceLock'),
                  title: strings.voiceLock,
                  icon: AppIcons.shield,
                  tone: IconTone.red,
                  value: switch (device.voiceLock) {
                    VoiceLock.off => strings.lockOffName,
                    VoiceLock.soft => strings.lockSoftName,
                    VoiceLock.strict => strings.lockStrictName,
                    _ => strings.unknownValue,
                  },
                  onTap: () => context.go(AppPaths.deviceVoiceLock(_id)),
                ),
              _FirmwareRow(device),
              ListRow(
                key: const Key('detail.services'),
                title: strings.servicesTitle,
                icon: AppIcons.grid,
                tone: IconTone.green,
                onTap: () => context.go(AppPaths.deviceServices(_id)),
              ),
            ],
          ),
          if (others.isNotEmpty) ...[
            const SizedBox(height: AppSpacing.l),
            GroupCard(children: [for (final property in others) row(property)]),
          ],
        ],
      ),
    );
  }
}

class _Note extends StatelessWidget {
  const _Note(this.message);

  final String message;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.fromLTRB(
      AppSpacing.note,
      AppSpacing.m,
      AppSpacing.note,
      0,
    ),
    child: Text(
      message,
      style: context.text.small,
      textAlign: TextAlign.center,
    ),
  );
}

/// Opens the characters, for the owner to choose this toy's.
class _CharacterRow extends ConsumerWidget {
  const _CharacterRow(this.device);

  final DeviceDetail device;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final strings = DevicesStrings.of(context);
    final agent = device.agent;
    var value = agent?.name ?? strings.unknownValue;
    if (agent != null) {
      final voice = ref.watch(agentVoiceProvider(agent.id)).value;
      // The voice is left out when both do not fit on the line.
      if (voice != null) {
        final both = '$value · $voice';
        final painter = TextPainter(
          text: TextSpan(text: both, style: context.text.rowValue),
          textDirection: Directionality.of(context),
          textScaler: MediaQuery.textScalerOf(context),
          maxLines: 1,
        )..layout();
        final width = MediaQuery.sizeOf(context).width
            .clamp(0, AppSizes.content);
        if (painter.width <= width * 0.44) value = both;
        painter.dispose();
      }
    }
    return ListRow(
      key: const Key('detail.character'),
      title: strings.character,
      icon: AppIcons.user,
      tone: IconTone.orange,
      value: value,
      onTap: device.bindingRole != BindingRole.owner
          ? null
          // Pushed, so that back returns here.
          : () => context.push(
              Uri(
                path: AppPaths.agents,
                queryParameters: {'device': device.id},
              ).toString(),
            ),
    );
  }
}

class _FirmwareRow extends ConsumerWidget {
  const _FirmwareRow(this.device);

  final DeviceDetail device;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final strings = DevicesStrings.of(context);
    final firmware = ref.watch(firmwareProvider(device.id)).value;
    final value = switch (firmware) {
      DeviceFirmware(available: _?, :final upgradeStatus) =>
        upgradeStatus == FirmwareUpgradeStatus.downloading
            ? strings.upgrading
            : upgradeStatus == FirmwareUpgradeStatus.pending
            ? strings.upgradeScheduled
            : strings.updateAvailable,
      _ => firmware?.currentVersion ?? device.firmwareVersion,
    };
    return ListRow(
      key: const Key('detail.firmware'),
      title: strings.firmwareTitle,
      icon: AppIcons.chip,
      value: value,
      onTap: () => context.go(AppPaths.deviceFirmware(device.id)),
    );
  }
}
