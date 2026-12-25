import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/brand/brand_controller.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_scaffold.dart';
import '../../../core/widgets/brand_mark.dart';
import '../../../core/widgets/cards.dart';
import '../../../core/widgets/external_link.dart';
import '../profile_strings.dart';
import 'profile_providers.dart';

/// About the app: brand, version, terms, privacy policy and licences.
class LegalPage extends ConsumerWidget {
  const LegalPage({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final strings = ProfileStrings.of(context);
    final brand = ref.watch(brandProvider);
    final version = ref.watch(appVersionProvider).value;
    final links = [
      (strings.terms, brand.termsUrl),
      (strings.privacy, brand.privacyUrl),
    ];
    return AppScaffold(
      header: SubPageBar(title: strings.about),
      body: ListView(
        padding: const EdgeInsets.only(bottom: AppSpacing.xxl),
        children: [
          const SizedBox(height: AppSpacing.xxl),
          const Center(child: BrandMark()),
          const SizedBox(height: AppSpacing.m),
          Text(
            brand.name,
            style: context.text.section,
            textAlign: TextAlign.center,
          ),
          if (version != null)
            Text(
              strings.version(version),
              style: context.text.small,
              textAlign: TextAlign.center,
            ),
          const SizedBox(height: AppSpacing.xxl),
          GroupCard(
            dividerIndent: AppSpacing.ml,
            children: [
              for (final (title, url) in links)
                if (url != null && url.isNotEmpty)
                  ListRow(
                    title: title,
                    onTap: () => unawaited(openWebPage(url)),
                  ),
              ListRow(
                title: strings.licenses,
                onTap: () => showLicensePage(
                  context: context,
                  useRootNavigator: true,
                  applicationName: brand.name,
                  applicationVersion: version,
                ),
              ),
            ],
          ),
        ],
      ),
    );
  }
}
