import 'package:flutter/foundation.dart';
import 'package:material_ui/material_ui.dart' show Color, ThemeMode;

import '../api/generated/app_api.dart' show Brand, DarkMode;
import '../theme/brand_palette.dart';

/// Features a brand can switch on. Names not listed here are ignored.
enum BrandFeature {
  smsLogin('sms_login'),
  emailLogin('email_login'),
  blufi('blufi'),

  /// Users may create characters and change their own.
  customAgents('custom_agents');

  const BrandFeature(this.wireName);

  final String wireName;
}

/// The brand in the form the UI needs.
@immutable
class BrandConfig {
  const BrandConfig({
    required this.name,
    required this.primaryColor,
    required this.themeMode,
    required this.features,
    this.secondaryColor,
    this.logoUrl,
    this.supportUrl,
    this.privacyUrl,
    this.termsUrl,
  });

  factory BrandConfig.fromBrand(Brand brand) => BrandConfig(
    name: brand.name,
    primaryColor: _color(brand.primaryColor) ?? defaultPrimary,
    secondaryColor: _color(brand.secondaryColor),
    themeMode: switch (brand.darkMode) {
      DarkMode.light => ThemeMode.light,
      DarkMode.dark => ThemeMode.dark,
      _ => ThemeMode.system,
    },
    features: {
      for (final feature in BrandFeature.values)
        if (brand.features.contains(feature.wireName)) feature,
    },
    logoUrl: brand.logoUrl,
    supportUrl: brand.supportUrl,
    privacyUrl: brand.privacyUrl,
    termsUrl: brand.termsUrl,
  );

  final String name;
  final Color primaryColor;
  final Color? secondaryColor;
  final ThemeMode themeMode;
  final Set<BrandFeature> features;
  final String? logoUrl;
  final String? supportUrl;
  final String? privacyUrl;
  final String? termsUrl;

  bool has(BrandFeature feature) => features.contains(feature);

  static Color? _color(String? hex) {
    if (hex == null || !RegExp(r'^#[0-9A-Fa-f]{6}$').hasMatch(hex)) return null;
    return Color(0xFF000000 | int.parse(hex.substring(1), radix: 16));
  }
}
