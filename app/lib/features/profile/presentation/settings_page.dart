import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/i18n/locales.dart';
import '../../../core/preferences/app_preferences.dart';
import '../../../core/session/session_store.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_scaffold.dart';
import '../../../core/widgets/cards.dart';
import '../data/profile_repository_provider.dart';
import '../profile_strings.dart';

/// The app's language, kept on this device.
class SettingsPage extends ConsumerWidget {
  const SettingsPage({super.key});

  /// Also tells the server, which writes text messages and mail.
  Future<void> _choose(WidgetRef ref, String? code) async {
    final saved = ref.read(appPreferencesProvider.notifier).setLanguage(code);
    final locale = ref.read(effectiveLocaleProvider).toLanguageTag();
    final repository = ref.read(profileRepositoryProvider);
    final session = ref.read(sessionStoreProvider);
    await saved;
    if (session.current == null) return;
    try {
      await session.updateUser(await repository.update(locale: locale));
    } on ApiException catch (error) {
      // The app is in the new language; only server texts keep the old one.
      debugPrint('Could not tell the server the language: $error');
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final strings = ProfileStrings.of(context);
    final chosen = ref.watch(appPreferencesProvider).languageCode;

    ListRow choice(String title, String? code) => ListRow(
      key: ValueKey('settings.language.${code ?? 'system'}'),
      title: title,
      selected: chosen == code,
      onTap: () => unawaited(_choose(ref, code)),
    );

    return AppScaffold(
      header: SubPageBar(title: strings.settings),
      body: ListView(
        padding: const EdgeInsets.only(bottom: AppSpacing.xxl),
        children: [
          SectionHeader(strings.language),
          GroupCard(
            dividerIndent: AppSpacing.ml,
            children: [
              choice(strings.followSystem, null),
              for (final language in appLocales)
                choice(language.nativeName, language.code),
            ],
          ),
        ],
      ),
    );
  }
}
