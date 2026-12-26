import 'package:material_ui/material_ui.dart';

import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_icons.dart';
import '../../../core/widgets/buttons.dart';
import '../../../core/widgets/cards.dart';
import '../../../core/widgets/content_width.dart';
import '../push_strings.dart';

/// A quiet note about a push that arrived while the app is in front. Its words
/// are the app's own, chosen by the kind.
class PushBanner extends StatelessWidget {
  const PushBanner({
    required this.kind,
    required this.onOpen,
    required this.onClose,
    super.key,
  });

  final String kind;
  final VoidCallback onOpen;
  final VoidCallback onClose;

  @override
  Widget build(BuildContext context) {
    final strings = PushStrings.of(context);
    return SafeArea(
      child: ContentWidth(
        child: Padding(
          padding: const EdgeInsets.only(top: AppSpacing.xs),
          child: Semantics(
            liveRegion: true,
            container: true,
            // Set off from the cards it floats over, in dark mode too.
            child: Container(
              margin: const EdgeInsets.symmetric(horizontal: AppSpacing.page),
              foregroundDecoration: BoxDecoration(
                border: Border.all(color: context.colors.faint),
                borderRadius: BorderRadius.circular(AppRadii.card),
              ),
              child: AppCard(
                margin: EdgeInsets.zero,
                onTap: onOpen,
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Row(
                      spacing: AppSpacing.xs,
                      children: [
                        AppIcon(
                          AppIcons.bell,
                          color: context.colors.primaryText,
                        ),
                        Expanded(
                          child: Text(
                            strings.banner(kind),
                            style: context.text.row,
                          ),
                        ),
                      ],
                    ),
                    Wrap(
                      alignment: WrapAlignment.end,
                      spacing: AppSpacing.l,
                      children: [
                        TextLink(
                          key: const Key('push.banner.close'),
                          label: strings.bannerClose,
                          onPressed: onClose,
                        ),
                        TextLink(
                          key: const Key('push.banner.open'),
                          label: strings.bannerOpen,
                          onPressed: onOpen,
                        ),
                      ],
                    ),
                  ],
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
