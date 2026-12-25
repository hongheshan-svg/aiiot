import 'package:material_ui/material_ui.dart';

import '../i18n/core_strings.dart';
import 'content_width.dart';
import 'message_view.dart';
import 'toy_avatar.dart';

typedef PlaceholderLink = ({String label, VoidCallback onTap});

/// Stands in for a page that is not built yet, with links to the pages that
/// will be reached from it.
class PlaceholderPage extends StatelessWidget {
  const PlaceholderPage({
    required this.title,
    required this.message,
    this.links = const [],
    super.key,
  });

  final String title;

  /// What the page will contain.
  final String message;
  final List<PlaceholderLink> links;

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(title: Text(title)),
    body: ContentWidth(
      child: ListView(
        padding: const EdgeInsets.fromLTRB(20, 8, 20, 32),
        children: [
          MessageView(
            image: const ToyAvatar(seed: 'a', awake: false, size: 88),
            title: CoreStrings.of(context).comingSoon,
            message: message,
          ),
          if (links.isNotEmpty)
            Card(
              child: Column(
                children: [
                  for (final link in links)
                    ListTile(
                      title: Text(link.label),
                      trailing: const Icon(Icons.chevron_right_rounded),
                      onTap: link.onTap,
                    ),
                ],
              ),
            ),
        ],
      ),
    ),
  );
}
