import 'package:material_ui/material_ui.dart';

import '../core/brand/brand_config.dart';
import '../core/theme/brand_palette.dart';
import '../core/theme/tokens.dart';

/// The theme of a brand. The tokens travel as theme extensions; the Material
/// settings below only make stock widgets agree with them.
ThemeData buildTheme(BrandConfig brand, Brightness brightness) {
  final colors = AppColors.of(
    brand.primaryColor,
    brand.secondaryColor ?? defaultSecondary,
    brightness,
  );
  final text = AppText(colors);

  final scheme =
      ColorScheme.fromSeed(
        seedColor: brand.primaryColor,
        brightness: brightness,
      ).copyWith(
        primary: colors.primary,
        onPrimary: colors.onPrimary,
        primaryContainer: colors.primaryTint,
        onPrimaryContainer: colors.ink,
        tertiary: colors.accent,
        error: colors.danger,
        onError: colors.onDanger,
        surface: colors.surface,
        onSurface: colors.ink,
        onSurfaceVariant: colors.secondary,
        outline: colors.faint,
        outlineVariant: colors.hairline,
        scrim: colors.mask,
      );

  return ThemeData(
    colorScheme: scheme,
    scaffoldBackgroundColor: colors.page,
    canvasColor: colors.surface,
    dividerColor: colors.hairline,
    extensions: [colors, text],
    // Touch-sized controls in the browser preview too.
    visualDensity: VisualDensity.standard,
    // No ripples or highlights; controls shrink when pressed instead.
    splashFactory: NoSplash.splashFactory,
    highlightColor: Colors.transparent,
    splashColor: Colors.transparent,
    textTheme: TextTheme(
      headlineMedium: text.title,
      headlineSmall: text.loginTitle,
      titleLarge: text.section,
      titleMedium: text.navTitle,
      titleSmall: text.cardName,
      bodyLarge: text.input,
      bodyMedium: text.regular,
      bodySmall: text.small,
      labelLarge: text.button,
      labelMedium: text.tiny,
      labelSmall: text.tab,
    ),
    textButtonTheme: TextButtonThemeData(
      style: TextButton.styleFrom(foregroundColor: colors.primaryText),
    ),
    textSelectionTheme: TextSelectionThemeData(cursorColor: colors.primary),
    progressIndicatorTheme: ProgressIndicatorThemeData(color: colors.primary),
    dividerTheme: DividerThemeData(color: colors.hairline, thickness: 0.5),
    dialogTheme: DialogThemeData(
      backgroundColor: colors.surface,
      elevation: 0,
      barrierColor: colors.mask,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(AppRadii.dialog),
      ),
    ),
    bottomSheetTheme: BottomSheetThemeData(
      backgroundColor: colors.surface,
      modalBackgroundColor: colors.surface,
      modalBarrierColor: colors.mask,
      elevation: 0,
      modalElevation: 0,
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(
          top: Radius.circular(AppRadii.sheet),
        ),
      ),
    ),
  );
}
