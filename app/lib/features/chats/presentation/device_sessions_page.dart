import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';

import '../../../core/routing/app_paths.dart';
import '../../../core/widgets/placeholder_page.dart';
import '../chats_strings.dart';

/// Placeholder. Will list the conversations of a device.
class DeviceSessionsPage extends StatelessWidget {
  const DeviceSessionsPage(this.deviceId, {super.key});

  final String deviceId;

  static const _sampleSessionId = '0193f9a0-2000-7000-8000-000000000001';

  @override
  Widget build(BuildContext context) {
    final strings = ChatsStrings.of(context);
    return PlaceholderPage(
      title: strings.sessions,
      message: strings.sessionsMessage,
      links: [
        (
          label: strings.sampleSession,
          onTap: () =>
              context.go(AppPaths.sessionMessages(deviceId, _sampleSessionId)),
        ),
      ],
    );
  }
}
