import 'package:flutter/widgets.dart';

/// A set of texts in every supported language.
///
/// Each feature declares an abstract class with one member per text and one
/// subclass per language. A missing translation is a compile error, and no file
/// is shared between features. See the README for the pattern.
class Strings<T extends Object> {
  const Strings({required this.zh, required this.en});

  final T zh;
  final T en;

  T of(BuildContext context) => resolve(Localizations.localeOf(context));

  T resolve(Locale locale) => locale.languageCode == 'en' ? en : zh;
}
