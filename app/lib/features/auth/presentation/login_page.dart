import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/brand/brand_config.dart';
import '../../../core/brand/brand_controller.dart';
import '../../../core/routing/app_paths.dart';
import '../../../core/session/session_store.dart';
import '../../../core/widgets/brand_logo.dart';
import '../../../core/widgets/content_width.dart';
import '../../../core/widgets/toy_avatar.dart';
import '../auth_strings.dart';
import 'auth_widgets.dart';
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
    final agreement = AgreementRow(
      agreed: _agreed,
      onChanged: (value) => setState(() => _agreed = value),
    );
    return Scaffold(
      body: ListView(
        padding: EdgeInsets.zero,
        children: [
          _Hero(brand: brand),
          ContentWidth(
            maxWidth: 440,
            child: Padding(
              padding: const EdgeInsets.fromLTRB(24, 24, 24, 32),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  if (expired) FormErrorText(strings.sessionExpired),
                  if (methods.length > 1) ...[
                    SegmentedButton<BrandFeature>(
                      showSelectedIcon: false,
                      segments: [
                        ButtonSegment(
                          value: BrandFeature.smsLogin,
                          label: Text(strings.byPhone),
                        ),
                        ButtonSegment(
                          value: BrandFeature.emailLogin,
                          label: Text(strings.byEmail),
                        ),
                      ],
                      selected: {?method},
                      onSelectionChanged: (selection) =>
                          setState(() => _method = selection.single),
                    ),
                    const SizedBox(height: 20),
                  ],
                  switch (method) {
                    BrandFeature.smsLogin => SmsLoginForm(
                      agreed: _agreed,
                      agreement: agreement,
                    ),
                    BrandFeature.emailLogin => EmailLoginForm(
                      agreed: _agreed,
                      agreement: agreement,
                    ),
                    _ => Text(strings.noMethods, textAlign: TextAlign.center),
                  },
                  if (brand.has(BrandFeature.emailLogin)) ...[
                    const SizedBox(height: 8),
                    TextButton(
                      onPressed: () => context.push(AppPaths.register),
                      child: Text(strings.goRegister),
                    ),
                  ],
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}

/// The brand's colour and name, with toys peeking over the edge unless the
/// brand has a logo.
class _Hero extends StatelessWidget {
  const _Hero({required this.brand});

  final BrandConfig brand;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    return Container(
      decoration: BoxDecoration(
        color: colors.primaryContainer,
        borderRadius: const BorderRadius.vertical(bottom: Radius.circular(32)),
      ),
      clipBehavior: Clip.antiAlias,
      child: SafeArea(
        bottom: false,
        child: Column(
          children: [
            const SizedBox(height: 32),
            Text(
              brand.name,
              style: theme.textTheme.headlineMedium?.copyWith(
                color: colors.onPrimaryContainer,
              ),
            ),
            const SizedBox(height: 4),
            Text(
              AuthStrings.of(context).tagline,
              style: theme.textTheme.bodyMedium?.copyWith(
                color: colors.onPrimaryContainer,
              ),
              textAlign: TextAlign.center,
            ),
            const SizedBox(height: 20),
            if (brand.logoUrl != null)
              const Padding(
                padding: EdgeInsets.only(bottom: 28),
                child: BrandLogo(),
              )
            else
              const SizedBox(
                height: 84,
                child: OverflowBox(
                  alignment: Alignment.topCenter,
                  maxHeight: 120,
                  child: Row(
                    mainAxisAlignment: MainAxisAlignment.center,
                    crossAxisAlignment: CrossAxisAlignment.end,
                    spacing: 12,
                    children: [
                      ToyAvatar(seed: 'a', awake: true, size: 88),
                      ToyAvatar(seed: 'c', awake: true, size: 116),
                      ToyAvatar(seed: 'b', awake: true, size: 88),
                    ],
                  ),
                ),
              ),
          ],
        ),
      ),
    );
  }
}
