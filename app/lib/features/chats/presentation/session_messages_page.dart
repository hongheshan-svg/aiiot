import 'package:flutter/widgets.dart';

import '../../../core/widgets/placeholder_page.dart';
import '../chats_strings.dart';

/// Placeholder. Will show the messages of a conversation.
class SessionMessagesPage extends StatelessWidget {
  const SessionMessagesPage(this.sessionId, {super.key});

  final String sessionId;

  @override
  Widget build(BuildContext context) {
    final strings = ChatsStrings.of(context);
    return PlaceholderPage(
      title: strings.messages,
      message: strings.messagesMessage,
    );
  }
}
