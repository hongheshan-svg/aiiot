import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/brand/brand_controller.dart';
import '../../../core/consent/consent_store.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_scaffold.dart';
import '../../../core/widgets/buttons.dart';
import '../../../core/widgets/cards.dart';
import '../../../core/widgets/language_switch.dart';
import '../../../core/widgets/legal_links.dart';
import '../consent_strings.dart';

/// The first page of the first launch. It loads nothing: not even the logo.
class ConsentPage extends ConsumerStatefulWidget {
  const ConsentPage({super.key});

  @override
  ConsumerState<ConsentPage> createState() => _ConsentPageState();
}

class _ConsentPageState extends ConsumerState<ConsentPage> {
  bool _declined = false;

  /// Only Android lets an app close itself.
  bool get _canExit =>
      !kIsWeb && defaultTargetPlatform == TargetPlatform.android;

  Future<void> _accept() => ref
      .read(consentStoreProvider)
      .accept(termsVersionOf(ref.read(brandProvider)));

  @override
  Widget build(BuildContext context) {
    final strings = ConsentStrings.of(context);
    final brand = ref.watch(brandProvider);
    final consent = ref.watch(consentStoreProvider);
    final updated =
        consent.accepted != null && !consent.covers(termsVersionOf(brand));
    final text = context.text;
    return PopScope(
      canPop: !_declined,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop) setState(() => _declined = false);
      },
      child: AppScaffold(
        header: Padding(
          padding: const EdgeInsetsDirectional.fromSTEB(20, 12, 16, 8),
          child: Row(
            children: [
              Expanded(child: Text(brand.name, style: text.section)),
              const LanguageSwitch(),
            ],
          ),
        ),
        body: Padding(
          padding: const EdgeInsets.only(bottom: AppSpacing.l),
          child: Align(
            alignment: Alignment.topCenter,
            child: AppCard(
              padding: const EdgeInsets.fromLTRB(20, 20, 20, 12),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Flexible(
                    child: SingleChildScrollView(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          if (updated) ...[
                            Text(
                              strings.updated,
                              style: text.small.copyWith(
                                color: context.colors.warning,
                              ),
                            ),
                            const SizedBox(height: AppSpacing.xs),
                          ],
                          Semantics(
                            header: true,
                            child: Text(
                              _declined ? strings.declinedTitle : strings.title,
                              style: text.section,
                            ),
                          ),
                          const SizedBox(height: AppSpacing.m),
                          if (_declined)
                            Text(
                              strings.declinedMessage(brand.name),
                              style: text.regular,
                            )
                          else
                            ..._terms(context, strings, brand.name),
                          if (_declined && !_canExit) ...[
                            const SizedBox(height: AppSpacing.m),
                            Semantics(
                              liveRegion: true,
                              child: Text(
                                strings.cannotExit,
                                style: text.regular.copyWith(
                                  color: context.colors.warning,
                                ),
                              ),
                            ),
                          ],
                        ],
                      ),
                    ),
                  ),
                  const SizedBox(height: AppSpacing.l),
                  AppButton(
                    key: const Key('consent.agree'),
                    label: _declined ? strings.agreeAndContinue : strings.agree,
                    onPressed: _accept,
                  ),
                  if (!_declined)
                    AppButton(
                      key: const Key('consent.decline'),
                      label: strings.decline,
                      kind: AppButtonKind.quiet,
                      onPressed: () => setState(() => _declined = true),
                    )
                  else if (_canExit)
                    AppButton(
                      label: strings.exit,
                      kind: AppButtonKind.quiet,
                      onPressed: () => unawaited(SystemNavigator.pop()),
                    ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }

  List<Widget> _terms(
    BuildContext context,
    ConsentStrings strings,
    String brand,
  ) {
    final text = context.text;
    return [
      Text(strings.intro(brand), style: text.regular),
      for (final point in strings.points)
        Padding(
          padding: const EdgeInsets.only(top: AppSpacing.xs),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text('• ', style: text.regular),
              Expanded(child: Text(point, style: text.regular)),
            ],
          ),
        ),
      const SizedBox(height: AppSpacing.xxs),
      LegalLinks(prefix: strings.readPrefix),
      Text(strings.closing, style: text.regular),
    ];
  }
}
