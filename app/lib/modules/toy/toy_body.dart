import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/api/api.dart';
import '../../core/brand/brand_config.dart';
import '../../core/brand/brand_controller.dart';
import '../../core/i18n/core_strings.dart';
import '../../core/modules/device_look.dart';
import '../../core/modules/product_module.dart';
import '../../core/routing/app_paths.dart';
import '../../core/theme/tokens.dart';
import '../../core/widgets/app_icons.dart';
import '../../core/widgets/cards.dart';
import '../../features/devices/presentation/device_controllers.dart';
import 'ai_notice.dart';
import 'device_orb.dart';
import 'toy_paths.dart';
import 'toy_providers.dart';
import 'toy_strings.dart';
import 'wake/data/wake_providers.dart';
import 'wake/wake_strings.dart';

/// The top of a toy's page: its orb and how it is.
class ToyHeader extends StatelessWidget {
  const ToyHeader({required this.page, super.key});

  final DevicePageData page;

  @override
  Widget build(BuildContext context) {
    final device = page.device;
    final strings = page.strings;
    final text = context.text;
    final lastSeen = device.lastSeenAt;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        const SizedBox(height: AppSpacing.l),
        Center(child: DeviceOrb(awake: page.awake)),
        const SizedBox(height: AppSpacing.m),
        Semantics(
          liveRegion: true,
          child: Text(
            statusText(strings, online: device.online, status: device.status),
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
      ],
    );
  }
}

/// What a toy can be adjusted to, and the pages about it.
class ToyBody extends ConsumerWidget {
  const ToyBody({required this.page, super.key});

  final DevicePageData page;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final device = page.device;
    final strings = ToyStrings.of(context);
    final volume = [
      for (final property in device.properties)
        if (property.id == 'volume') property,
    ];
    final others = [
      for (final property in device.properties)
        if (property.id != 'volume') property,
    ];
    // Shown only when the server offers it for this toy.
    final wake = ref.watch(wakeProvider(device.id)).value;
    final wakeStrings = WakeStrings.of(context);
    return Column(
      children: [
        GroupCard(
          children: [
            for (final property in volume) page.row(property),
            ListRow(
              key: const Key('detail.conversations'),
              title: strings.conversations,
              icon: AppIcons.chat,
              tone: IconTone.purple,
              onTap: () => context.go(ToyPaths.sessions(device.id)),
            ),
            _CharacterRow(device),
            if (wake != null)
              ListRow(
                key: const Key('detail.wakeWord'),
                title: wakeStrings.title,
                icon: AppIcons.mic,
                tone: IconTone.green,
                value: switch (wake.sensitivity.toJson()) {
                  'low' => wakeStrings.low,
                  'medium' => wakeStrings.medium,
                  'high' => wakeStrings.high,
                  _ => page.strings.unknownValue,
                },
                onTap: () => context.go(ToyPaths.wake(device.id)),
              ),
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
                  _ => page.strings.unknownValue,
                },
                onTap: () => context.go(ToyPaths.voiceLock(device.id)),
              ),
            _FirmwareRow(page),
            ListRow(
              key: const Key('detail.services'),
              title: page.strings.servicesTitle,
              icon: AppIcons.grid,
              tone: IconTone.green,
              onTap: () => context.go(AppPaths.deviceServices(device.id)),
            ),
          ],
        ),
        if (others.isNotEmpty) ...[
          const SizedBox(height: AppSpacing.l),
          GroupCard(
            children: [for (final property in others) page.row(property)],
          ),
        ],
      ],
    );
  }
}

/// Opens the characters, for the owner to choose this toy's.
class _CharacterRow extends ConsumerWidget {
  const _CharacterRow(this.device);

  final DeviceDetail device;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final strings = ToyStrings.of(context);
    final agent = device.agent;
    var value = agent?.name ?? '—';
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
          : () => context.push(ToyPaths.agentsForDevice(device.id)),
    );
  }
}

class _FirmwareRow extends ConsumerWidget {
  const _FirmwareRow(this.page);

  final DevicePageData page;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final strings = page.strings;
    final device = page.device;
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
