import 'dart:ui' show Locale;

/// A language the app ships.
class AppLocale {
  const AppLocale(this.locale, this.nativeName);

  final Locale locale;

  /// The language's name in itself, shown where the user picks one.
  final String nativeName;

  String get code => locale.languageCode;
}

/// The one list of the app's languages; everything about supported languages
/// derives from it. The first is used when the system's is not listed.
///
/// To add one: add it here, give every `Strings` class a subclass for it, and
/// add its error messages. `test/core/i18n_test.dart` reports what is missing.
const appLocales = [
  AppLocale(Locale('zh', 'CN'), '中文'),
  AppLocale(Locale('en'), 'English'),
];

final supportedLocales = [for (final language in appLocales) language.locale];
