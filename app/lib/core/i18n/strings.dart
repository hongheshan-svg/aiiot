import 'package:flutter/widgets.dart';

import 'locales.dart';

/// A set of texts in every supported language.
///
/// Each feature declares an abstract class with one member per text and one
/// subclass per language. A missing text is a compile error and a missing
/// language fails a test; no file is shared between features. See the README
/// for the pattern.
class Strings<T extends Object> {
  const Strings(this.byLanguage);

  /// By language code.
  final Map<String, T> byLanguage;

  T of(BuildContext context) => resolve(Localizations.localeOf(context));

  T resolve(Locale locale) =>
      byLanguage[locale.languageCode] ?? byLanguage[appLocales.first.code]!;
}
