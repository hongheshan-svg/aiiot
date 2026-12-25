import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/i18n/formats.dart';
import '../../../core/paging/paged_notifier.dart';
import '../../../core/routing/app_paths.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_icons.dart';
import '../../../core/widgets/app_scaffold.dart';
import '../../../core/widgets/cards.dart';
import '../../../core/widgets/legal_links.dart';
import '../../../core/widgets/message_view.dart';
import '../chats_strings.dart';
import 'chats_controllers.dart';
import 'session_length.dart';

/// The conversations of one toy.
class DeviceSessionsPage extends ConsumerStatefulWidget {
  const DeviceSessionsPage(this.deviceId, {super.key});

  final String deviceId;

  @override
  ConsumerState<DeviceSessionsPage> createState() => _DeviceSessionsPageState();
}

class _DeviceSessionsPageState extends ConsumerState<DeviceSessionsPage> {
  bool _stale = false;

  String get _id => widget.deviceId;

  Future<void> _refresh() async {
    try {
      await ref.read(sessionsProvider(_id).notifier).refresh();
      if (mounted) setState(() => _stale = false);
    } on ApiException catch (error) {
      if (!mounted) return;
      setState(() => _stale = true);
      showError(context, error);
    }
  }

  @override
  Widget build(BuildContext context) {
    final strings = ChatsStrings.of(context);
    final sessions = ref.watch(sessionsProvider(_id));
    return AppScaffold(
      header: SubPageBar(title: strings.sessions),
      body: switch (sessions) {
        AsyncValue(:final value?) => _list(value),
        AsyncValue(:final error?, isLoading: false) => ErrorView(
          message:
              error is ApiException && error.matches(ErrorCode.deviceNotFound)
              ? strings.deviceNotFound
              : null,
          onRetry: () => ref.invalidate(sessionsProvider(_id)),
        ),
        _ => const LoadingView(),
      },
    );
  }

  Widget _list(Paged<ChatSession> sessions) {
    final strings = ChatsStrings.of(context);
    final controller = ref.read(sessionsProvider(_id).notifier);
    return AppRefresh(
      onRefresh: _refresh,
      onLoadMore: controller.loadMore,
      child: ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        padding: const EdgeInsets.only(bottom: AppSpacing.xxl),
        children: [
          if (_stale) RetryBanner(onTap: () => unawaited(_refresh())),
          Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: AppSpacing.note,
              vertical: AppSpacing.m,
            ),
            child: Column(
              spacing: AppSpacing.xxs,
              children: [
                Text(
                  strings.sessionsNote,
                  style: context.text.small,
                  textAlign: TextAlign.center,
                ),
                const AiNotice(),
              ],
            ),
          ),
          if (sessions.items.isEmpty && !sessions.hasMore)
            MessageView(icon: AppIcons.chat, message: strings.noSessions)
          else ...[
            if (sessions.items.isNotEmpty)
              GroupCard(
                children: [for (final session in sessions.items) _row(session)],
              ),
            LoadMoreFooter(
              loading: sessions.loadingMore,
              hasMore: sessions.hasMore,
              onLoadMore: () => unawaited(controller.loadMore()),
            ),
          ],
        ],
      ),
    );
  }

  Widget _row(ChatSession session) {
    final strings = ChatsStrings.of(context);
    final minutes = sessionMinutes(session);
    final summary = session.summary ?? '';
    return ListRow(
      key: ValueKey(session.id),
      title: AppFormats.of(context).dateTime(session.startedAt),
      subtitle: [
        ?session.agent?.name,
        minutes == null ? strings.ongoing : strings.minutes(minutes),
      ].join(' · '),
      detail: summary.isEmpty ? null : summary,
      icon: AppIcons.chat,
      tone: IconTone.purple,
      onTap: () => context.go(AppPaths.sessionMessages(_id, session.id)),
    );
  }
}
