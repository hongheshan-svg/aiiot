import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/api/api.dart';
import '../../core/i18n/core_strings.dart';
import '../../core/i18n/formats.dart';
import '../../core/modules/device_look.dart';
import '../../core/modules/device_strings.dart';
import '../../core/modules/product_module.dart';
import '../../core/theme/tokens.dart';
import '../../core/widgets/app_icons.dart';
import '../../features/devices/presentation/device_controllers.dart';
import 'generic_body.dart';
import 'generic_card.dart';

/// Draws any product from what the server sends: its words, icon and colour,
/// the values of its card and the sections of its page. A product needs no
/// module of its own, and no new app, to be usable.
class GenericModule extends ProductModule {
  const GenericModule();

  @override
  Set<String> get names => const {'generic'};

  @override
  AppIcons get icon => AppIcons.chip;

  @override
  IconTone get tone => IconTone.blue;

  @override
  bool get raisesAlarms => true;

  @override
  HomeCardSpan get span => HomeCardSpan.full;

  @override
  DeviceStrings strings(Locale locale, ProductDisplay display) =>
      DeviceStrings.generic(locale, DeviceWords.of(display));

  @override
  Widget homeCard(BuildContext context, Device device, VoidCallback onTap) =>
      GenericCard(
        device: device,
        strings: strings(Localizations.localeOf(context), device.display),
        icon: icon,
        tone: tone,
        onTap: onTap,
      );

  @override
  String? statusDetail(BuildContext context, DevicePageData page) => null;

  @override
  AppHalo halo({required bool awake}) => awake ? AppHalo.home : AppHalo.off;

  @override
  Widget deviceHeader(BuildContext context, DevicePageData page) =>
      DeviceHeader(page: page, icon: icon, tone: tone);

  @override
  Widget deviceBody(BuildContext context, DevicePageData page) =>
      GenericBody(page: page);

  @override
  Future<void> refreshDevice(WidgetRef ref, String deviceId) async {
    ref.invalidate(servicesProvider(deviceId));
    ref.invalidate(childrenProvider(deviceId));
  }
}

/// The icon, state and last contact of a device.
class DeviceHeader extends StatelessWidget {
  const DeviceHeader({
    required this.page,
    required this.icon,
    required this.tone,
    super.key,
  });

  final DevicePageData page;
  final AppIcons icon;
  final IconTone tone;

  @override
  Widget build(BuildContext context) {
    final device = page.device;
    final strings = page.strings;
    final text = context.text;
    final lastSeen = device.lastSeenAt;
    return Column(
      children: [
        const SizedBox(height: AppSpacing.m),
        ExcludeSemantics(
          child: ProductIcon(
            display: device.display,
            fallback: icon,
            tone: tone,
            awake: page.awake,
            size: 72,
          ),
        ),
        const SizedBox(height: AppSpacing.m),
        Semantics(
          liveRegion: true,
          child: Text(
            statusText(strings, online: device.online, status: device.status),
            style: text.section,
            textAlign: TextAlign.center,
          ),
        ),
        // A device with no readings of its own has no time of data to show,
        // only when it was last heard from.
        if (lastSeen != null && (!device.online || device.properties.isEmpty))
          Text(
            strings.lastSeen(relativeTime(context, lastSeen)),
            style: text.body,
            textAlign: TextAlign.center,
          ),
        if (!device.online && (page.shadow?.reported.isNotEmpty ?? false))
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: AppSpacing.note),
            child: Text(
              strings.staleValues,
              style: text.small.copyWith(color: context.colors.warning),
              textAlign: TextAlign.center,
            ),
          )
        else if (page.shadow?.updatedAt case final at?
            when device.properties.isNotEmpty)
          Text(
            strings.dataFrom(AppFormats.of(context).dateTime(at)),
            style: text.small,
            textAlign: TextAlign.center,
          ),
      ],
    );
  }
}
