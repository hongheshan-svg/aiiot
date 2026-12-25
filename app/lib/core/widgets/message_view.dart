// Loading, empty and failed states, and pull-to-refresh. A page is never blank.

import 'dart:async';

import 'package:material_ui/material_ui.dart';

import '../i18n/core_strings.dart';
import '../theme/tokens.dart';
import 'app_icons.dart';
import 'buttons.dart';
import 'cards.dart';

export 'overlays.dart' show showError, showMessage;

const _statePadding = EdgeInsets.symmetric(horizontal: 32, vertical: 56);

/// The spinner of a page that is loading. There are no skeletons.
class LoadingView extends StatelessWidget {
  const LoadingView({super.key});

  @override
  Widget build(BuildContext context) => Center(
    child: Padding(
      padding: _statePadding,
      child: SizedBox.square(
        dimension: 28,
        child: CircularProgressIndicator(
          strokeWidth: 2.6,
          semanticsLabel: CoreStrings.of(context).loading,
        ),
      ),
    ),
  );
}

/// The empty state: grey icon disc, a sentence, and optionally a button.
class MessageView extends StatelessWidget {
  const MessageView({
    required this.message,
    this.icon = AppIcons.info,
    this.actionLabel,
    this.onAction,
    super.key,
  });

  final String message;
  final AppIcons icon;
  final String? actionLabel;
  final VoidCallback? onAction;

  @override
  Widget build(BuildContext context) => Center(
    child: Padding(
      padding: _statePadding,
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          IconCircle(icon, tone: IconTone.gray, size: AppSizes.stateCircle),
          const SizedBox(height: AppSpacing.l),
          Semantics(
            liveRegion: true,
            child: Text(
              message,
              style: context.text.body,
              textAlign: TextAlign.center,
            ),
          ),
          if (actionLabel case final label?) ...[
            const SizedBox(height: AppSpacing.l),
            // At least 200 wide; a longer translation widens it.
            ConstrainedBox(
              constraints: const BoxConstraints(minWidth: 200),
              child: AppButton(
                label: label,
                onPressed: onAction,
                expand: false,
              ),
            ),
          ],
        ],
      ),
    ),
  );
}

/// [MessageView] for a failed first load, with a retry button.
class ErrorView extends StatelessWidget {
  const ErrorView({required this.onRetry, this.message, super.key});

  final VoidCallback onRetry;

  /// Instead of the general "couldn't load", for example "no such device".
  final String? message;

  @override
  Widget build(BuildContext context) {
    final strings = CoreStrings.of(context);
    return MessageView(
      icon: AppIcons.alert,
      message: message ?? strings.loadFailed,
      actionLabel: strings.retry,
      onAction: onRetry,
    );
  }
}

/// Pull-to-refresh, and loading the next page near the end of the list. The
/// [child] is a scroll view with `AlwaysScrollableScrollPhysics`.
class AppRefresh extends StatelessWidget {
  const AppRefresh({
    required this.onRefresh,
    required this.child,
    this.onLoadMore,
    super.key,
  });

  /// Reports its own failures.
  final Future<void> Function() onRefresh;

  /// Called when less than 200 remains below.
  final Future<void> Function()? onLoadMore;
  final Widget child;

  @override
  Widget build(BuildContext context) => RefreshIndicator(
    onRefresh: onRefresh,
    color: context.colors.primary,
    backgroundColor: context.colors.surface,
    child: NotificationListener<ScrollEndNotification>(
      onNotification: (notification) {
        if (notification.metrics.extentAfter < 200) {
          if (onLoadMore case final more?) unawaited(more());
        }
        return false;
      },
      child: child,
    ),
  );
}

/// The end of a paginated list: a spinner, a link to load more, or nothing.
class LoadMoreFooter extends StatelessWidget {
  const LoadMoreFooter({
    required this.loading,
    required this.hasMore,
    required this.onLoadMore,
    super.key,
  });

  final bool loading;
  final bool hasMore;
  final VoidCallback onLoadMore;

  @override
  Widget build(BuildContext context) {
    if (!hasMore) return const SizedBox.shrink();
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(AppSpacing.m),
        child: loading
            ? const SizedBox.square(
                dimension: 20,
                child: CircularProgressIndicator(strokeWidth: 2.4),
              )
            : TextLink(
                label: CoreStrings.of(context).loadMore,
                onPressed: onLoadMore,
              ),
      ),
    );
  }
}

/// Shown above old content after a reload failed; tapping tries again.
class RetryBanner extends StatelessWidget {
  const RetryBanner({required this.onTap, this.message, super.key});

  final VoidCallback onTap;
  final String? message;

  @override
  Widget build(BuildContext context) => AppCard(
    color: context.colors.warningTint,
    radius: AppRadii.banner,
    shadow: false,
    padding: const EdgeInsets.symmetric(
      horizontal: AppSpacing.ml,
      vertical: AppSpacing.m,
    ),
    onTap: onTap,
    child: Semantics(
      liveRegion: true,
      button: true,
      child: Text(
        message ?? CoreStrings.of(context).refreshFailed,
        style: context.text.small.copyWith(color: context.colors.warning),
      ),
    ),
  );
}

/// How something the user did ended: a large disc, a card saying what happened,
/// and what to do next.
class ResultView extends StatelessWidget {
  const ResultView({
    required this.icon,
    required this.tone,
    required this.title,
    this.message,
    this.actions = const [],
    super.key,
  });

  final AppIcons icon;
  final IconTone tone;
  final String title;
  final String? message;

  /// Buttons and links, stacked.
  final List<Widget> actions;

  @override
  Widget build(BuildContext context) => SingleChildScrollView(
    padding: const EdgeInsets.symmetric(vertical: AppSpacing.xxl),
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Center(child: IconCircle(icon, tone: tone, size: 72)),
        const SizedBox(height: AppSpacing.l),
        AppCard(
          child: Semantics(
            liveRegion: true,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Text(
                  title,
                  style: context.text.row,
                  textAlign: TextAlign.center,
                ),
                if (message case final message?) ...[
                  const SizedBox(height: AppSpacing.xxs),
                  Text(
                    message,
                    style: context.text.regular,
                    textAlign: TextAlign.center,
                  ),
                ],
              ],
            ),
          ),
        ),
        const SizedBox(height: AppSpacing.l),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: AppSpacing.page),
          child: Column(children: actions),
        ),
      ],
    ),
  );
}
