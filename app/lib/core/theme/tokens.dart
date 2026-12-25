// The design tokens of the app (docs/app-design.md, section 2). Pages take
// colours and text styles from `context.colors` and `context.text`, and sizes
// from the constants below. Nothing outside this folder writes a colour.

import 'package:material_ui/material_ui.dart';

import 'brand_palette.dart';

/// Fill of the round icon backgrounds.
enum IconTone { blue, orange, yellow, purple, green, red, gray }

/// The soft glow behind a page.
enum AppHalo {
  /// The default.
  home,

  /// Adding a device, and the pages of some products.
  violet,

  /// An offline device.
  off,
}

/// One elliptical glow: [x] is a fraction of the width, [y] is measured from
/// the top of the safe area.
@immutable
class HaloSpot {
  const HaloSpot(this.color, this.radiusX, this.radiusY, this.x, this.y);

  final Color color;
  final double radiusX;
  final double radiusY;
  final double x;
  final double y;
}

abstract final class AppSpacing {
  static const xxs = 4.0;
  static const xs = 8.0;
  static const s = 10.0;
  static const m = 12.0;
  static const ml = 14.0;
  static const l = 16.0;
  static const xl = 20.0;
  static const xxl = 24.0;

  /// Left and right margin of a page.
  static const page = 20.0;

  /// Indent of explanatory text.
  static const note = 24.0;

  /// Between cards.
  static const cardGap = 12.0;
}

abstract final class AppRadii {
  static const device = 24.0;
  static const sheet = 24.0;
  static const dialog = 24.0;
  static const card = 22.0;
  static const segment = 22.0;
  static const segmentThumb = 19.0;
  static const code = 20.0;
  static const mode = 20.0;
  static const bubble = 18.0;
  static const toast = 16.0;
  static const banner = 14.0;
  static const button = 26.0;
  static const checkbox = 6.0;
  static const bar = 3.0;
}

abstract final class AppSizes {
  static const button = 52.0;
  static const row = 54.0;
  static const formRow = 56.0;
  static const roundButton = 38.0;
  static const addButton = 40.0;
  static const touch = 48.0;
  static const icon = 20.0;
  static const chevron = 16.0;
  static const tabIcon = 24.0;
  static const rowCircle = 30.0;
  static const cardCircle = 38.0;
  static const stateCircle = 64.0;

  /// Width of phone content on tablets and in the browser preview.
  static const content = 560.0;
}

abstract final class AppMotion {
  static const press = Duration(milliseconds: 120);
  static const toggle = Duration(milliseconds: 160);
  static const sheet = Duration(milliseconds: 240);
  static const breathe = Duration(milliseconds: 1800);
  static const pressedScale = 0.97;
}

/// Every colour of the app, for one brand and one brightness.
@immutable
class AppColors extends ThemeExtension<AppColors> {
  const AppColors({
    required this.brightness,
    required this.primary,
    required this.onPrimary,
    required this.primaryText,
    required this.primaryTint,
    required this.accent,
    required this.page,
    required this.surface,
    required this.ink,
    required this.regular,
    required this.secondary,
    required this.muted,
    required this.faint,
    required this.danger,
    required this.onDanger,
    required this.success,
    required this.warning,
    required this.warningTint,
    required this.alertTint,
    required this.alertText,
    required this.hairline,
    required this.switchOff,
    required this.roundOff,
    required this.disabledFill,
    required this.tabBar,
    required this.tabIdle,
    required this.mask,
    required this.toastBackground,
    required this.onToast,
    required this.onTone,
    required this.thumb,
    required this.shadow,
    required this.tones,
    required this.logoGradient,
    required this.avatarGradient,
    required this.halos,
    required this.orbOuter,
    required this.orbMiddle,
    required this.orbShadow,
  });

  /// The colours of a brand with [primary] and [secondary].
  factory AppColors.of(Color primary, Color secondary, Brightness brightness) {
    final dark = brightness == Brightness.dark;
    final isDefaultPrimary = primary == defaultPrimary;
    final isDefaultSecondary = secondary == defaultSecondary;
    const lightInk = Color(0xFF1C1F26);
    final surface = dark ? const Color(0xFF1A1D24) : white;

    // The specification's table values for the default brand; the formulas of
    // section 6 for every other one.
    final blue = isDefaultPrimary
        ? const [Color(0xFF5B9BFF), defaultPrimary]
        : [mix(primary, white, 0.25), primary];
    final purple = isDefaultSecondary
        ? const [Color(0xFF9D86FF), defaultSecondary]
        : [mix(secondary, white, 0.30), secondary];

    Color glow(Color color) =>
        dark ? color.withValues(alpha: color.a * 0.2) : color;
    final homeLeft = glow(
      isDefaultSecondary
          ? const Color(0xFFE9E0FF)
          : mix(secondary, white, 0.84),
    );
    final homeRight = glow(
      isDefaultPrimary ? const Color(0xFFD3E2FF) : mix(primary, white, 0.8),
    );
    final violet = glow(
      isDefaultSecondary ? const Color(0xFFE4DBFF) : mix(secondary, white, 0.8),
    );
    final off = glow(const Color(0xFFE4E6EC));
    // Dark halos fade the light colours, so they would turn grey-white without
    // the brand's own hue.
    Color halo(Color light, Color strong) =>
        dark ? strong.withValues(alpha: 0.2) : light;

    return AppColors(
      brightness: brightness,
      primary: primary,
      onPrimary: textOn(primary, lightInk),
      primaryText: readable(primary, surface, towards: dark ? white : black),
      primaryTint: dark
          ? mix(primary, surface, 0.75)
          : isDefaultPrimary
          ? const Color(0xFFE6EEFF)
          : mix(primary, white, 0.88),
      accent: dark ? mix(secondary, white, 0.3) : secondary,
      page: dark ? const Color(0xFF101217) : const Color(0xFFF3F4F7),
      surface: surface,
      ink: dark ? const Color(0xFFF2F3F5) : lightInk,
      regular: dark ? const Color(0xFFC5CAD3) : const Color(0xFF414B5A),
      secondary: dark ? const Color(0xFF9AA2B1) : const Color(0xFF7B8494),
      muted: dark ? const Color(0xFF868E9D) : const Color(0xFF8A93A3),
      faint: dark ? const Color(0xFF525968) : const Color(0xFFC2C8D2),
      danger: dark ? const Color(0xFFF0655C) : const Color(0xFFD32F2F),
      onDanger: dark ? lightInk : white,
      success: dark ? const Color(0xFF4CD38C) : const Color(0xFF15804A),
      warning: dark ? const Color(0xFFFFC266) : const Color(0xFF9A5B00),
      warningTint: dark ? const Color(0xFF33270F) : const Color(0xFFFFF4DF),
      alertTint: dark ? const Color(0xFF3A1F1D) : const Color(0xFFFFECEA),
      alertText: dark ? const Color(0xFFFF8A80) : const Color(0xFFC9291F),
      hairline: (dark ? white : lightInk).withValues(alpha: 0.12),
      switchOff: dark ? const Color(0xFF3A404C) : const Color(0xFFD5DBE4),
      roundOff: dark ? const Color(0xFF262A33) : const Color(0xFFF0F2F6),
      disabledFill: dark ? const Color(0xFF2A2F38) : const Color(0xFFE4E8EF),
      tabBar: dark ? const Color(0xFF15171D) : const Color(0xFFFBFBFD),
      tabIdle: dark ? const Color(0xFF6C7483) : const Color(0xFF9BA3B1),
      mask: dark
          ? black.withValues(alpha: 0.56)
          : lightInk.withValues(alpha: 0.32),
      toastBackground: (dark ? const Color(0xFF3A404C) : lightInk).withValues(
        alpha: 0.9,
      ),
      onToast: white,
      onTone: white,
      thumb: white,
      shadow: lightInk,
      tones: {
        IconTone.blue: blue,
        IconTone.orange: const [Color(0xFFFFB257), Color(0xFFFF8A1F)],
        IconTone.yellow: const [Color(0xFFFFD75E), Color(0xFFFFB800)],
        IconTone.purple: purple,
        IconTone.green: const [Color(0xFF4CD38C), Color(0xFF1FA463)],
        IconTone.red: const [Color(0xFFFF7B73), Color(0xFFE5352B)],
        IconTone.gray: dark
            ? const [Color(0xFF4A515E), Color(0xFF4A515E)]
            : const [Color(0xFFC9CED8), Color(0xFFC9CED8)],
      },
      logoGradient: [
        primary,
        isDefaultPrimary ? const Color(0xFF5B8DFF) : mix(primary, white, 0.25),
      ],
      avatarGradient: [
        isDefaultPrimary ? const Color(0xFF7FB0FF) : mix(primary, white, 0.4),
        primary,
      ],
      halos: {
        AppHalo.home: [
          HaloSpot(halo(homeLeft, secondary), 360, 260, 0, -60),
          HaloSpot(halo(homeRight, primary), 420, 300, 0.85, -40),
        ],
        AppHalo.violet: [HaloSpot(halo(violet, secondary), 460, 420, 0.5, 180)],
        AppHalo.off: [HaloSpot(off, 460, 420, 0.5, 180)],
      },
      orbOuter: purple.first.withValues(alpha: 0.08),
      orbMiddle: purple.first.withValues(alpha: 0.14),
      orbShadow: purple.last.withValues(alpha: 0.35),
    );
  }

  final Brightness brightness;

  /// Fill of primary buttons, selection, switches, sliders, progress.
  final Color primary;
  final Color onPrimary;

  /// The primary colour as text: links and the current tab.
  final Color primaryText;
  final Color primaryTint;

  /// The toy's colour (the brand's secondary colour), for step bars and the
  /// like. Icon circles use [IconTone.purple].
  final Color accent;
  final Color page;
  final Color surface;
  final Color ink;
  final Color regular;
  final Color secondary;
  final Color muted;
  final Color faint;
  final Color danger;
  final Color onDanger;
  final Color success;
  final Color warning;
  final Color warningTint;
  final Color alertTint;
  final Color alertText;
  final Color hairline;
  final Color switchOff;
  final Color roundOff;
  final Color disabledFill;
  final Color tabBar;
  final Color tabIdle;
  final Color mask;
  final Color toastBackground;
  final Color onToast;

  /// Icons and initials on a tone or logo gradient.
  final Color onTone;

  /// The knob of switches and sliders.
  final Color thumb;
  final Color shadow;
  final Map<IconTone, List<Color>> tones;
  final List<Color> logoGradient;
  final List<Color> avatarGradient;
  final Map<AppHalo, List<HaloSpot>> halos;

  /// Rings and shadow of the toy's orb on the device page.
  final Color orbOuter;
  final Color orbMiddle;
  final Color orbShadow;

  bool get isDark => brightness == Brightness.dark;

  /// White (surface) with an opacity: round buttons 0.85, chips 0.79, offline
  /// cards 0.5.
  Color glass(double opacity) => surface.withValues(alpha: opacity);

  /// Background of the selected segment.
  Color get segmentTrack => ink.withValues(alpha: 0.06);

  /// Round icon fill: top slightly left to bottom slightly right.
  LinearGradient tone(IconTone tone) => _diagonal(tones[tone]!);

  LinearGradient get logo => LinearGradient(
    begin: Alignment.topLeft,
    end: Alignment.bottomRight,
    colors: logoGradient,
  );

  LinearGradient get avatar => _diagonal(avatarGradient);

  static LinearGradient _diagonal(List<Color> colors) => LinearGradient(
    begin: const Alignment(-0.34, -0.94),
    end: const Alignment(0.34, 0.94),
    colors: colors,
  );

  /// Cards cast no shadow in the dark.
  List<BoxShadow> get cardShadow =>
      isDark ? const [] : [_shadow(1, 2, 0.03), _shadow(8, 24, 0.05)];

  /// Round buttons and the selected segment.
  List<BoxShadow> get roundShadow => [_shadow(2, 10, 0.08)];

  /// Solid round keys.
  List<BoxShadow> get keyShadow => [_shadow(4, 18, 0.10)];

  BoxShadow _shadow(double y, double blur, double opacity) => BoxShadow(
    color: shadow.withValues(alpha: opacity),
    offset: Offset(0, y),
    blurRadius: blur,
  );

  @override
  AppColors copyWith() => this;

  @override
  AppColors lerp(AppColors? other, double t) =>
      other == null || t < 0.5 ? this : other;
}

/// The type scale. Each style already has its usual colour; use `copyWith` for
/// another token. `button` and `tab` take the colour of their control.
@immutable
class AppText extends ThemeExtension<AppText> {
  AppText(AppColors colors)
    : title = _style(32, 40, FontWeight.w700, colors.ink, spacing: -0.4),
      loginTitle = _style(26, 34, FontWeight.w600, colors.ink),
      value = _style(22, 28, FontWeight.w600, colors.ink, spacing: -0.3),
      section = _style(20, 28, FontWeight.w600, colors.ink),
      navTitle = _style(17, 22, FontWeight.w600, colors.ink),
      row = _style(16, 22, FontWeight.w500, colors.ink),
      button = _style(16, 22, FontWeight.w600, null),
      input = _style(16, 22, FontWeight.w400, colors.ink),
      cardName = _style(15, 20, FontWeight.w600, colors.ink),
      rowValue = _style(15, 20, FontWeight.w400, colors.muted),
      body = _style(14, 20, FontWeight.w400, colors.secondary),
      regular = _style(14, 22, FontWeight.w400, colors.regular),
      small = _style(13, 18, FontWeight.w400, colors.secondary),
      tiny = _style(12, 16, FontWeight.w400, colors.secondary),
      tab = _style(11, 14, FontWeight.w400, null);

  final TextStyle title;
  final TextStyle loginTitle;
  final TextStyle value;
  final TextStyle section;
  final TextStyle navTitle;
  final TextStyle row;
  final TextStyle button;
  final TextStyle input;
  final TextStyle cardName;
  final TextStyle rowValue;
  final TextStyle body;
  final TextStyle regular;
  final TextStyle small;
  final TextStyle tiny;
  final TextStyle tab;

  static TextStyle _style(
    double size,
    double line,
    FontWeight weight,
    Color? color, {
    double spacing = 0,
  }) => TextStyle(
    fontSize: size,
    height: line / size,
    fontWeight: weight,
    letterSpacing: spacing,
    color: color,
  );

  @override
  AppText copyWith() => this;

  @override
  AppText lerp(AppText? other, double t) =>
      other == null || t < 0.5 ? this : other;
}

extension AppThemeContext on BuildContext {
  AppColors get colors => Theme.of(this).extension<AppColors>()!;
  AppText get text => Theme.of(this).extension<AppText>()!;
}
