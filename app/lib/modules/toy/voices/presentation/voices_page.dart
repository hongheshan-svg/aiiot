import 'dart:async';
import 'dart:math';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../../core/api/api.dart';
import '../../../../core/audio/clip_play_button.dart';
import '../../../../core/brand/brand_config.dart';
import '../../../../core/brand/brand_controller.dart';
import '../../../../core/i18n/core_strings.dart';
import '../../../../core/theme/tokens.dart';
import '../../../../core/widgets/app_icons.dart';
import '../../../../core/widgets/app_scaffold.dart';
import '../../../../core/widgets/buttons.dart';
import '../../../../core/widgets/cards.dart';
import '../../../../core/widgets/message_view.dart';
import '../../../../core/widgets/overlays.dart';
import '../../toy_paths.dart';
import '../data/voices_repository_provider.dart';
import '../voices_strings.dart';
import 'voices_controller.dart';

/// The user's cloned voices: their state, their sample and deleting them.
class VoicesPage extends ConsumerStatefulWidget {
  const VoicesPage({super.key});

  /// How often a voice in training is asked after.
  static const pollInterval = Duration(seconds: 5);

  @override
  ConsumerState<VoicesPage> createState() => _VoicesPageState();
}

class _VoicesPageState extends ConsumerState<VoicesPage> {
  late final AppLifecycleListener _lifecycle;
  Timer? _timer;
  bool _foreground = true;
  bool _current = true;
  bool _stale = false;

  @override
  void initState() {
    super.initState();
    _lifecycle = AppLifecycleListener(
      // No frame may be drawn in the background, so the timer stops here.
      onHide: () {
        _foreground = false;
        _timer?.cancel();
        _timer = null;
      },
      onShow: () {
        _foreground = true;
        unawaited(_refresh(quiet: true));
        setState(() {});
      },
    );
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final current = ModalRoute.isCurrentOf(context) ?? true;
    if (current && !_current) unawaited(_refresh(quiet: true));
    _current = current;
  }

  @override
  void dispose() {
    _lifecycle.dispose();
    _timer?.cancel();
    super.dispose();
  }

  Future<void> _refresh({bool quiet = false}) async {
    try {
      await ref.read(myVoicesProvider.notifier).refresh();
      if (mounted) setState(() => _stale = false);
    } on ApiException catch (error) {
      if (!mounted) return;
      setState(() => _stale = true);
      if (!quiet) showError(context, error);
    }
  }

  /// Polls only while something is in training and the page is looked at.
  void _poll(List<Voice>? voices) {
    final busy =
        _foreground &&
        _current &&
        (voices?.any((voice) => voice.status == VoiceStatus.training) ?? false);
    if (!busy) {
      _timer?.cancel();
      _timer = null;
    } else {
      _timer ??= Timer.periodic(
        VoicesPage.pollInterval,
        (_) => unawaited(ref.read(myVoicesProvider.notifier).poll()),
      );
    }
  }

  Future<void> _record() async {
    await context.push<Object?>(ToyPaths.recordVoice);
  }

  Future<void> _delete(Voice voice) async {
    final strings = VoicesStrings.of(context);
    final core = CoreStrings.of(context);
    final confirmed = await showConfirmDialog(
      context,
      title: strings.deleteTitle(voice.name),
      message: strings.deleteMessage,
      confirmLabel: core.delete,
      destructive: true,
    );
    if (!confirmed || !mounted) return;
    final overlay = Overlay.of(context, rootOverlay: true);
    try {
      await ref.read(voicesRepositoryProvider).delete(voice.id);
      showMessageOn(overlay, strings.deleted);
    } on ApiException catch (error) {
      if (!mounted) return;
      if (error.matches(ErrorCode.voiceNotFound)) {
        // Already gone is what was asked for.
        showMessage(context, strings.deleted);
      } else if (error.outcomeUnknown) {
        showMessage(context, core.resultUncertain);
      } else {
        showError(context, error);
      }
    }
    if (mounted) await _refresh(quiet: true);
  }

  @override
  Widget build(BuildContext context) {
    final strings = VoicesStrings.of(context);
    final voices = ref.watch(myVoicesProvider);
    _poll(voices.value);
    return AppScaffold(
      header: SubPageBar(title: strings.title),
      body: switch (voices) {
        AsyncValue(:final value?) => _content(value),
        AsyncValue(error: _?, isLoading: false) => ErrorView(
          onRetry: () => ref.invalidate(myVoicesProvider),
        ),
        _ => const LoadingView(),
      },
    );
  }

  Widget _content(List<Voice> voices) {
    final strings = VoicesStrings.of(context);
    final brand = ref.watch(brandProvider);
    final enabled = brand.has(BrandFeature.voiceClone);
    final limit = brand.voiceCloneLimit;
    final used = voices
        .where((voice) => voice.status != VoiceStatus.failed)
        .length;
    final left = max(0, limit - used);

    Widget note(String message) => Padding(
      padding: const EdgeInsets.symmetric(
        horizontal: AppSpacing.note,
        vertical: AppSpacing.xs,
      ),
      child: Text(
        message,
        style: context.text.small,
        textAlign: TextAlign.center,
      ),
    );

    return AppRefresh(
      onRefresh: _refresh,
      child: ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        padding: const EdgeInsets.only(bottom: AppSpacing.xxl),
        children: [
          if (_stale) RetryBanner(onTap: () => unawaited(_refresh())),
          Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: AppSpacing.note,
              vertical: AppSpacing.s,
            ),
            child: Text(strings.intro, style: context.text.small),
          ),
          if (voices.isEmpty)
            MessageView(
              icon: AppIcons.mic,
              message: !enabled
                  ? strings.off
                  : limit == 0
                  ? strings.cannotRecord
                  : strings.empty,
              actionLabel: enabled && limit > 0 ? strings.record : null,
              onAction: () => unawaited(_record()),
            )
          else ...[
            GroupCard(
              children: [
                for (final voice in voices)
                  _VoiceRow(
                    voice,
                    onDelete: () => unawaited(_delete(voice)),
                    key: ValueKey(voice.id),
                  ),
              ],
            ),
            if (!enabled)
              note(strings.off)
            else ...[
              note(strings.remaining(left, limit)),
              if (left == 0)
                note(strings.full)
              else
                Padding(
                  padding: const EdgeInsets.fromLTRB(
                    AppSpacing.page,
                    AppSpacing.s,
                    AppSpacing.page,
                    0,
                  ),
                  child: AppButton(
                    label: strings.record,
                    onPressed: () => unawaited(_record()),
                  ),
                ),
            ],
          ],
        ],
      ),
    );
  }
}

class _VoiceRow extends StatelessWidget {
  const _VoiceRow(this.voice, {required this.onDelete, super.key});

  final Voice voice;
  final VoidCallback onDelete;

  @override
  Widget build(BuildContext context) {
    final strings = VoicesStrings.of(context);
    final status = voice.status;
    final url = voice.sampleUrl;
    final source = url == null || url.isEmpty ? null : Uri.tryParse(url);
    return ListRow(
      icon: AppIcons.mic,
      tone: status == VoiceStatus.ready
          ? IconTone.green
          : status == VoiceStatus.training
          ? IconTone.orange
          : IconTone.gray,
      title: voice.name,
      subtitle: status == VoiceStatus.ready
          ? strings.ready
          : status == VoiceStatus.training
          ? strings.training
          : switch (voice.failureCode) {
              VoiceFailureCode.audioUnusable => strings.failedUnusable,
              VoiceFailureCode.rejected => strings.failedRejected,
              VoiceFailureCode.providerError => strings.failedProvider,
              VoiceFailureCode.timeout => strings.failedTimeout,
              _ => strings.failedOther,
            },
      trailingAction: true,
      trailing: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (status == VoiceStatus.ready && source != null)
            ClipPlayButton(
              id: 'voice:${voice.id}',
              source: source,
              playLabel: '${strings.play} ${voice.name}',
              stopLabel: '${strings.stop} ${voice.name}',
              failureMessage: strings.cannotPlay,
            ),
          TextLink(label: CoreStrings.of(context).delete, onPressed: onDelete),
        ],
      ),
    );
  }
}
