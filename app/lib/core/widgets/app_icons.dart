import 'package:flutter_svg/flutter_svg.dart';
import 'package:material_ui/material_ui.dart';

/// Every icon of the app. This is the only file that knows where the artwork
/// comes from: the SVG files of `assets/icons`, or a Material icon where the
/// set has none.
enum AppIcons {
  alert,
  back(mirrored: true),
  bell,
  bulb,
  chat,
  chip,
  clock,
  file,
  gauge,
  gear,
  grid,
  home,
  info,
  link,
  mic,
  minus,
  moon,
  more,
  next(mirrored: true),
  play,
  plus,
  power,
  scan,
  share,
  shield,
  sparkle,
  sun,
  user,
  volume,
  wifi,

  // Not part of the icon set.
  plug(material: Icons.power_rounded),
  check(material: Icons.check_rounded);

  const AppIcons({this.material, this.mirrored = false});

  final IconData? material;

  /// Flips in right-to-left languages.
  final bool mirrored;

  String get asset => 'assets/icons/$name.svg';
}

/// Draws one of [AppIcons] in a single colour, by default the surrounding
/// [IconTheme]'s. Decorative unless it has a [semanticLabel].
class AppIcon extends StatelessWidget {
  const AppIcon(
    this.icon, {
    this.size = 20,
    this.color,
    this.semanticLabel,
    super.key,
  });

  final AppIcons icon;
  final double size;
  final Color? color;
  final String? semanticLabel;

  @override
  Widget build(BuildContext context) {
    final color =
        this.color ??
        IconTheme.of(context).color ??
        Theme.of(context).colorScheme.onSurface;
    if (icon.material case final data?) {
      return Icon(data, size: size, color: color, semanticLabel: semanticLabel);
    }
    return SvgPicture.asset(
      icon.asset,
      width: size,
      height: size,
      matchTextDirection: icon.mirrored,
      colorFilter: ColorFilter.mode(color, BlendMode.srcIn),
      semanticsLabel: semanticLabel,
      excludeFromSemantics: semanticLabel == null,
    );
  }
}
