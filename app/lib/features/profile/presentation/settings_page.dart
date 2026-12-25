import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/i18n/locales.dart';
import '../../../core/preferences/app_preferences.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_scaffold.dart';
import '../../../core/widgets/cards.dart';
import '../profile_strings.dart';

/// The app's language, kept on this device.
class SettingsPage extends ConsumerWidget {
  const SettingsPage({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final strings = ProfileStrings.of(context);
    final chosen = ref.watch(appPreferencesProvider).languageCode;

    ListRow choice(String title, String? code) => ListRow(
      title: title,
      selected: chosen == code,
      onTap: () => unawaited(
        ref.read(appPreferencesProvider.notifier).setLanguage(code),
      ),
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
