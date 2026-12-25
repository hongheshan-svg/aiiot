import 'dart:convert';
import 'dart:ui' show Locale, PlatformDispatcher;

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart' show ThemeMode;

import '../i18n/locales.dart';
import '../storage/key_value_store.dart';

/// Choices the user makes in the settings page. Null follows the system or brand.
@immutable
class AppPreferences {
  const AppPreferences({this.languageCode, this.themeMode});

  final String? languageCode;
  final ThemeMode? themeMode;
}

class AppPreferencesController extends Notifier<AppPreferences> {
  static const _key = 'aiiot.preferences';

  @override
  AppPreferences build() => const AppPreferences();

  Future<void> restore() async {
    final raw = await ref.read(plainStoreProvider).read(_key);
    if (raw == null) return;
    final json = jsonDecode(raw) as Map<String, dynamic>;
    state = AppPreferences(
      languageCode: json['language'] as String?,
      themeMode: ThemeMode.values.asNameMap()[json['theme']],
    );
  }

  /// A language code of `appLocales`, or null to follow the system.
  Future<void> setLanguage(String? code) =>
      _save(AppPreferences(languageCode: code, themeMode: state.themeMode));

  /// Null follows the brand's setting.
  Future<void> setThemeMode(ThemeMode? mode) =>
      _save(AppPreferences(languageCode: state.languageCode, themeMode: mode));

  Future<void> _save(AppPreferences value) {
    state = value;
    return ref
        .read(plainStoreProvider)
        .write(
          _key,
          jsonEncode({
            'language': value.languageCode,
            'theme': value.themeMode?.name,
          }),
        );
  }
}

final appPreferencesProvider =
    NotifierProvider<AppPreferencesController, AppPreferences>(
      AppPreferencesController.new,
    );

/// Invalidated by the app widget when the system language changes.
final platformLocaleProvider = Provider<Locale>(
  (ref) => PlatformDispatcher.instance.locale,
);

/// The language in use: the user's choice, else the system's, else the first of
/// `appLocales`.
final effectiveLocaleProvider = Provider<Locale>((ref) {
  final code =
      ref.watch(appPreferencesProvider).languageCode ??
      ref.watch(platformLocaleProvider).languageCode;
  return supportedLocales.firstWhere(
    (locale) => locale.languageCode == code,
    orElse: () => supportedLocales.first,
  );
});
