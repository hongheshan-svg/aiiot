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
  customAgents('custom_agents'),

  /// Users may clone voices.
  voiceClone('voice_clone'),

  /// Family members, their voiceprints and the voice lock of devices.
  voiceprint('voiceprint');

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
    this.termsVersion = '1',
    this.voiceCloneLimit = 0,
    this.phoneCallingCodes = const [],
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
    termsVersion: brand.termsVersion,
    voiceCloneLimit: brand.voiceCloneLimit,
    phoneCallingCodes: brand.phoneCallingCodes,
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

  /// The version of the terms and the privacy policy together.
  final String termsVersion;

  /// Cloned voices an account may have in `training` or `ready`.
  final int voiceCloneLimit;

  /// Calling codes offered at sign-in, in order. Empty when not said.
  final List<String> phoneCallingCodes;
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
