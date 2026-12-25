import 'dart:async';

import 'package:flutter/gestures.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../brand/brand_controller.dart';
import '../i18n/core_strings.dart';
import '../theme/tokens.dart';
import 'controls.dart';
import 'external_link.dart';

/// [prefix] followed by links to the brand's terms and privacy policy, flowing
/// as one paragraph in any language.
class LegalLinks extends ConsumerStatefulWidget {
  const LegalLinks({
    required this.prefix,
    this.onPrefixTap,
    this.textAlign = TextAlign.start,
    super.key,
  });

  final String prefix;
  final VoidCallback? onPrefixTap;
  final TextAlign textAlign;

  @override
  ConsumerState<LegalLinks> createState() => _LegalLinksState();
}

class _LegalLinksState extends ConsumerState<LegalLinks> {
  final _prefix = TapGestureRecognizer();
  final _terms = TapGestureRecognizer();
  final _privacy = TapGestureRecognizer();

  @override
  void dispose() {
    _prefix.dispose();
    _terms.dispose();
    _privacy.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final strings = CoreStrings.of(context);
    final brand = ref.watch(brandProvider);
    final link = TextStyle(color: context.colors.primaryText);
    _prefix.onTap = widget.onPrefixTap;
    _terms.onTap = () => unawaited(openWebPage(brand.termsUrl));
    _privacy.onTap = () => unawaited(openWebPage(brand.privacyUrl));
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: AppSpacing.m),
      child: Text.rich(
        TextSpan(
          children: [
            TextSpan(
              text: '${widget.prefix} ',
              recognizer: widget.onPrefixTap == null ? null : _prefix,
            ),
            TextSpan(text: strings.terms, style: link, recognizer: _terms),
            TextSpan(text: ' ${strings.and} '),
            TextSpan(text: strings.privacy, style: link, recognizer: _privacy),
          ],
        ),
        style: context.text.small.copyWith(height: 1.8),
        textAlign: widget.textAlign,
      ),
    );
  }
}

/// Consent to the brand's terms. Starts unchecked: consent must be given
/// actively.
class AgreementRow extends StatelessWidget {
  const AgreementRow({
    required this.agreed,
    required this.onChanged,
    super.key,
  });

  final bool agreed;
  final ValueChanged<bool> onChanged;

  @override
  Widget build(BuildContext context) {
    final strings = CoreStrings.of(context);
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: AppSpacing.l),
      child: Row(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          AppCheckbox(
            key: const Key('agreement'),
            value: agreed,
            semanticLabel:
                '${strings.agreed} ${strings.terms} ${strings.and} '
                '${strings.privacy}',
            onChanged: onChanged,
          ),
          Flexible(
            child: LegalLinks(
              prefix: strings.agreed,
              onPrefixTap: () => onChanged(!agreed),
            ),
          ),
        ],
      ),
    );
  }
}

/// The notice that answers come from a model. Shown wherever the toy talks.
class AiNotice extends StatelessWidget {
  const AiNotice({super.key});

  @override
  Widget build(BuildContext context) => Text(
    CoreStrings.of(context).aiNotice,
    style: context.text.tiny,
    textAlign: TextAlign.center,
  );
}
