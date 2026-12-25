import 'package:material_ui/material_ui.dart';

import '../i18n/core_strings.dart';
import '../theme/tokens.dart';
import 'app_icons.dart';
import 'app_scaffold.dart';
import 'cards.dart';
import 'message_view.dart';

typedef PlaceholderLink = ({String label, VoidCallback onTap});

/// Stands in for a page that is not built yet, with links to the pages that
/// will be reached from it.
class PlaceholderPage extends StatelessWidget {
  const PlaceholderPage({
    required this.title,
    required this.message,
    this.links = const [],
    this.tabRoot = false,
    super.key,
  });

  final String title;

  /// What the page will contain.
  final String message;
  final List<PlaceholderLink> links;

  /// The first page of a tab has a large title and no back button.
  final bool tabRoot;

  @override
  Widget build(BuildContext context) => AppScaffold(
    header: tabRoot ? TabHeader(title: title) : SubPageBar(title: title),
    body: ListView(
      padding: const EdgeInsets.only(bottom: AppSpacing.xxl),
      children: [
        MessageView(
          icon: AppIcons.sparkle,
          message: '${CoreStrings.of(context).comingSoon}\n$message',
        ),
        if (links.isNotEmpty)
          GroupCard(
            dividerIndent: AppSpacing.ml,
            children: [
              for (final link in links)
                ListRow(title: link.label, onTap: link.onTap),
            ],
          ),
      ],
    ),
  );
}
