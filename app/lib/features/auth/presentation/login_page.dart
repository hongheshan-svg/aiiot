import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/brand/brand_config.dart';
import '../../../core/brand/brand_controller.dart';
import '../../../core/routing/app_paths.dart';
import '../../../core/session/session_store.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_scaffold.dart';
import '../../../core/widgets/brand_mark.dart';
import '../../../core/widgets/buttons.dart';
import '../../../core/widgets/controls.dart';
import '../../../core/widgets/language_switch.dart';
import '../../../core/widgets/legal_links.dart';
import '../auth_strings.dart';
import 'email_login_form.dart';
import 'sms_login_form.dart';

/// Sign-in by SMS code or by email, whichever the brand offers.
class LoginPage extends ConsumerStatefulWidget {
  const LoginPage({super.key});

  @override
  ConsumerState<LoginPage> createState() => _LoginPageState();
}

class _LoginPageState extends ConsumerState<LoginPage> {
  BrandFeature _method = BrandFeature.smsLogin;
  bool _agreed = false;

  @override
  Widget build(BuildContext context) {
    final strings = AuthStrings.of(context);
    final brand = ref.watch(brandProvider);
    final methods = [
      for (final feature in [BrandFeature.smsLogin, BrandFeature.emailLogin])
        if (brand.has(feature)) feature,
    ];
    final method = methods.contains(_method) ? _method : methods.firstOrNull;
    final expired =
        ref.watch(sessionStoreProvider).lastEnd == SessionEnd.expired;
    final text = context.text;
    final footer = Column(
      children: [
        const SizedBox(height: AppSpacing.xs),
        Wrap(
          alignment: WrapAlignment.center,
          spacing: AppSpacing.xxl,
          children: [
            if (method == BrandFeature.emailLogin)
              TextLink(
                key: const Key('login.register'),
                label: strings.goRegister,
                onPressed: () => unawaited(context.push(AppPaths.register)),
              ),
            const LanguageSwitch(),
          ],
        ),
        AgreementRow(
          agreed: _agreed,
          onChanged: (value) => setState(() => _agreed = value),
        ),
      ],
    );
    return AppScaffold(
      body: ListView(
        keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
        padding: const EdgeInsets.only(top: 32, bottom: AppSpacing.xxl),
        children: [
          const Center(child: BrandMark()),
          const SizedBox(height: AppSpacing.l),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: AppSpacing.page),
            child: Column(
              children: [
                Semantics(
                  header: true,
                  child: Text(
                    strings.welcome(brand.name),
                    style: text.loginTitle,
                    textAlign: TextAlign.center,
                  ),
                ),
                const SizedBox(height: AppSpacing.xxs),
                Text(
                  strings.tagline,
                  style: text.body,
                  textAlign: TextAlign.center,
                ),
                if (expired) ...[
                  const SizedBox(height: AppSpacing.xs),
                  Semantics(
                    liveRegion: true,
                    child: Text(strings.sessionExpired, style: text.small),
                  ),
                ],
                const SizedBox(height: AppSpacing.xxl),
                if (methods.length > 1) ...[
                  SegmentedControl<BrandFeature>(
                    segments: {
                      BrandFeature.smsLogin: strings.byPhone,
                      BrandFeature.emailLogin: strings.byEmail,
                    },
                    selected: method!,
                    onChanged: (value) => setState(() => _method = value),
                  ),
                  const SizedBox(height: AppSpacing.l),
                ],
              ],
            ),
          ),
          switch (method) {
            BrandFeature.smsLogin => SmsLoginForm(
              agreed: _agreed,
              footer: footer,
            ),
            BrandFeature.emailLogin => EmailLoginForm(
              agreed: _agreed,
              footer: footer,
            ),
            _ => Column(
              children: [
                Text(strings.noMethods, style: text.body),
                footer,
              ],
            ),
          },
        ],
      ),
    );
  }
}
