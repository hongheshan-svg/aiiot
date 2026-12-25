/// How a device is drawn from its `display`: icon, accent colour and state.
library;

import 'package:material_ui/material_ui.dart';

import '../api/api.dart';
import '../theme/brand_palette.dart';
import '../theme/tokens.dart';
import '../widgets/app_icons.dart';
import '../widgets/cards.dart';
import 'device_strings.dart';

/// The icon of the name the server sends, or [fallback] for one the app does
/// not have.
AppIcons productIcon(String name, AppIcons fallback) => switch (name) {
  'device' => AppIcons.chip,
  'gateway' => AppIcons.link,
  'meter' => AppIcons.gauge,
  'light' || 'bulb' => AppIcons.bulb,
  'plug' => AppIcons.plug,
  'camera' || 'scan' => AppIcons.scan,
  _ => AppIcons.values.asNameMap()[name] ?? fallback,
};

/// `#RRGGBB`, or null for anything else.
Color? parseAccent(String? value) {
  if (value == null || !RegExp(r'^#[0-9a-fA-F]{6}$').hasMatch(value)) {
    return null;
  }
  return Color(0xFF000000 | int.parse(value.substring(1), radix: 16));
}

/// The accent as text or a thin mark on a card: readable in light and dark.
Color accentText(Color accent, AppColors colors) =>
    readable(accent, colors.surface, towards: colors.isDark ? white : black);

/// The round icon of a product, in its accent colour when it has one.
class ProductIcon extends StatelessWidget {
  const ProductIcon({
    required this.display,
    required this.fallback,
    required this.tone,
    this.awake = true,
    this.size = AppSizes.cardCircle,
    super.key,
  });

  final ProductDisplay display;
  final AppIcons fallback;
  final IconTone tone;

  /// Grey when false.
  final bool awake;
  final double size;

  @override
  Widget build(BuildContext context) {
    final icon = productIcon(display.icon, fallback);
    final accent = parseAccent(display.accentColor);
    if (!awake || accent == null) {
      return IconCircle(icon, tone: awake ? tone : IconTone.gray, size: size);
    }
    // Dark enough for the white icon on it.
    final fill = readable(accent, white);
    return Container(
      width: size,
      height: size,
      alignment: Alignment.center,
      decoration: BoxDecoration(shape: BoxShape.circle, color: fill),
      child: AppIcon(icon, size: size * 0.53, color: white),
    );
  }
}

bool isAwake({required bool online, required DeviceStatus status}) =>
    online && status == DeviceStatus.active;

/// Online, offline, not yet activated or disabled.
String statusText(
  DeviceStrings strings, {
  required bool online,
  required DeviceStatus status,
}) => status == DeviceStatus.disabled
    ? strings.disabled
    : status == DeviceStatus.inactive
    ? strings.inactive
    : online
    ? strings.online
    : strings.offline;
