import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../i18n/core_strings.dart';
import '../i18n/locales.dart';
import '../preferences/app_preferences.dart';
import 'buttons.dart';
import 'cards.dart';
import 'overlays.dart';

/// The link that changes the language. With two languages it names the other one
/// and switches to it; with more it names the current one and opens a list.
class LanguageSwitch extends ConsumerWidget {
  const LanguageSwitch({this.languages = appLocales, super.key});

  final List<AppLocale> languages;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final code = Localizations.localeOf(context).languageCode;
    final current = languages.firstWhere(
      (language) => language.code == code,
      orElse: () => languages.first,
    );
    void choose(String code) =>
        unawaited(ref.read(appPreferencesProvider.notifier).setLanguage(code));
    if (languages.length == 2) {
      final other = languages.firstWhere((language) => language != current);
      return TextLink(
        label: other.nativeName,
        onPressed: () => choose(other.code),
      );
    }
    return TextLink(
      label: current.nativeName,
      onPressed: () => unawaited(
        showAppSheet<void>(
          context,
          title: CoreStrings.of(context).language,
          builder: (context) => Column(
            children: [
              for (final language in languages)
                ListRow(
                  title: language.nativeName,
                  selected: language == current,
                  onTap: () {
                    choose(language.code);
                    Navigator.of(context).pop();
                  },
                ),
            ],
          ),
        ),
      ),
    );
  }
}
