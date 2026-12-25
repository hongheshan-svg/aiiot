import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/brand/brand_config.dart';
import '../../../core/brand/brand_controller.dart';
import '../../../core/i18n/core_strings.dart';
import '../../../core/i18n/formats.dart';
import '../../../core/paging/paged_notifier.dart';
import '../../../core/routing/app_paths.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_icons.dart';
import '../../../core/widgets/app_scaffold.dart';
import '../../../core/widgets/buttons.dart';
import '../../../core/widgets/legal_links.dart';
import '../../../core/widgets/message_view.dart';
import '../../../core/widgets/overlays.dart';
import '../chats_strings.dart';
import '../data/chats_repository_provider.dart';
import 'chats_controllers.dart';
import 'session_length.dart';

/// What was said in one conversation.
class SessionMessagesPage extends ConsumerStatefulWidget {
  const SessionMessagesPage({
    required this.deviceId,
    required this.sessionId,
    super.key,
  });

  final String deviceId;
  final String sessionId;

  @override
  ConsumerState<SessionMessagesPage> createState() =>
      _SessionMessagesPageState();
}

class _SessionMessagesPageState extends ConsumerState<SessionMessagesPage> {
  bool _stale = false;
  bool _deleting = false;

  String get _id => widget.sessionId;

  Future<void> _refresh() async {
    try {
      ref.invalidate(sessionProvider(_id));
      await ref.read(messagesProvider(_id).notifier).refresh();
      if (mounted) setState(() => _stale = false);
    } on ApiException catch (error) {
      if (!mounted) return;
      setState(() => _stale = true);
      showError(context, error);
    }
  }

  Future<void> _delete() async {
    final strings = ChatsStrings.of(context);
    final uncertain = CoreStrings.of(context).resultUncertain;
    final confirmed = await showConfirmDialog(
      context,
      title: strings.deleteTitle,
      message: strings.deleteMessage,
      confirmLabel: CoreStrings.of(context).delete,
      destructive: true,
    );
    if (!confirmed || !mounted) return;
    final overlay = Overlay.of(context, rootOverlay: true);
    final repository = ref.read(chatsRepositoryProvider);
    setState(() => _deleting = true);
    try {
      await repository.deleteSession(_id);
    } on ApiException catch (error) {
      // Already gone is what was asked for.
      if (!error.matches(ErrorCode.chatSessionNotFound)) {
        if (!mounted) return;
        setState(() => _deleting = false);
        if (error.code == ApiException.timeout ||
            error.code == ApiException.network) {
          showMessage(context, uncertain);
        } else {
          showError(context, error);
        }
        return;
      }
    }
    if (!mounted) return;
    ref.read(sessionsProvider(widget.deviceId).notifier).remove(_id);
    showMessageOn(overlay, strings.deleted);
    context.go(AppPaths.deviceSessions(widget.deviceId));
  }

  @override
  Widget build(BuildContext context) {
    final strings = ChatsStrings.of(context);
    final messages = ref.watch(messagesProvider(_id));
    return AppScaffold(
      header: SubPageBar(title: strings.messages),
      body: switch (messages) {
        AsyncValue(:final value?) => _list(value),
        AsyncValue(:final error?, isLoading: false) => ErrorView(
          message:
              error is ApiException &&
                  error.matches(ErrorCode.chatSessionNotFound)
              ? strings.sessionGone
              : null,
          onRetry: () => ref.invalidate(messagesProvider(_id)),
        ),
        _ => const LoadingView(),
      },
    );
  }

  Widget _list(Paged<ChatMessage> messages) {
    final strings = ChatsStrings.of(context);
    final controller = ref.read(messagesProvider(_id).notifier);
    // Without it the head shows only when the first words were said.
    final session = ref.watch(sessionProvider(_id)).value;
    // With voiceprints an unrecognised voice may as well be a grown-up's.
    final recognition = ref.watch(brandProvider).has(BrandFeature.voiceprint);
    final owner = ref.watch(ownsDeviceProvider(widget.deviceId)).value ?? false;
    final start = session?.startedAt ?? messages.items.firstOrNull?.createdAt;
    final minutes = session == null ? null : sessionMinutes(session);
    // Tool calls are not part of what was said; unknown roles may not be either.
    final said = [
      for (final message in messages.items)
        if ((message.role == ChatRole.user ||
                message.role == ChatRole.assistant) &&
            message.text.trim().isNotEmpty)
          message,
    ];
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
                if (start != null)
                  Text(
                    [
                      AppFormats.of(context).dateTime(start),
                      if (minutes != null) strings.minutes(minutes),
                    ].join(' · '),
                    style: context.text.small,
                    textAlign: TextAlign.center,
                  ),
                const AiNotice(),
              ],
            ),
          ),
          if (said.isEmpty && !messages.hasMore)
            MessageView(icon: AppIcons.chat, message: strings.noText)
          else
            for (final message in said)
              _Bubble(
                message,
                unknownSpeaker: recognition ? strings.speaker : strings.child,
                key: ValueKey(message.id),
              ),
          LoadMoreFooter(
            loading: messages.loadingMore,
            hasMore: messages.hasMore,
            onLoadMore: () => unawaited(controller.loadMore()),
          ),
          if (owner) ...[
            const SizedBox(height: AppSpacing.l),
            AppButton(
              key: const Key('session.delete'),
              label: strings.delete,
              kind: AppButtonKind.dangerText,
              busy: _deleting,
              onPressed: () => unawaited(_delete()),
            ),
          ],
        ],
      ),
    );
  }
}

/// The child speaks from the end side, the toy from the start side.
class _Bubble extends StatelessWidget {
  const _Bubble(this.message, {required this.unknownSpeaker, super.key});

  final ChatMessage message;

  /// Who spoke when nobody was recognised.
  final String unknownSpeaker;

  @override
  Widget build(BuildContext context) {
    final strings = ChatsStrings.of(context);
    final child = message.role == ChatRole.user;
    final width = MediaQuery.sizeOf(context).width.clamp(0, AppSizes.content);
    return MergeSemantics(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(
          AppSpacing.page,
          AppSpacing.s,
          AppSpacing.page,
          0,
        ),
        child: Column(
          crossAxisAlignment: child
              ? CrossAxisAlignment.end
              : CrossAxisAlignment.start,
          children: [
            Text(
              child ? message.speakerName ?? unknownSpeaker : strings.toy,
              style: context.text.tiny,
            ),
            const SizedBox(height: AppSpacing.xxs),
            Container(
              constraints: BoxConstraints(maxWidth: width * 0.76),
              padding: const EdgeInsets.symmetric(
                horizontal: AppSpacing.ml,
                vertical: AppSpacing.s,
              ),
              decoration: BoxDecoration(
                color: child
                    ? context.colors.primaryTint
                    : context.colors.surface,
                borderRadius: BorderRadius.circular(AppRadii.bubble),
              ),
              child: Text(
                message.text,
                style: context.text.regular.copyWith(color: context.colors.ink),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
