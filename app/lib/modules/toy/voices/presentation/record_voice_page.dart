import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../../core/api/api.dart';
import '../../../../core/audio/clip_play_button.dart';
import '../../../../core/audio/clip_player.dart';
import '../../../../core/brand/brand_config.dart';
import '../../../../core/brand/brand_controller.dart';
import '../../../../core/errors/error_messages.dart';
import '../../../../core/i18n/core_strings.dart';
import '../../../../core/recorder/recorder_controller.dart';
import '../../../../core/recorder/recorder_host.dart';
import '../../../../core/recorder/recorder_strings.dart';
import '../../../../core/recorder/recorder_widgets.dart';
import '../../../../core/recorder/recording_source.dart';
import '../../../../core/theme/tokens.dart';
import '../../../../core/widgets/app_icons.dart';
import '../../../../core/widgets/app_scaffold.dart';
import '../../../../core/widgets/buttons.dart';
import '../../../../core/widgets/cards.dart';
import '../../../../core/widgets/controls.dart';
import '../../../../core/widgets/external_link.dart';
import '../../../../core/widgets/inputs.dart';
import '../../../../core/widgets/message_view.dart';
import '../../../../core/widgets/overlays.dart';
import '../../toy_paths.dart';
import '../data/voices_repository_provider.dart';
import '../voices_strings.dart';

/// Records the user's voice in three steps: consent, getting ready, reading and
/// uploading. Nothing is kept by the server before the upload succeeds.
class RecordVoicePage extends ConsumerStatefulWidget {
  const RecordVoicePage({super.key});

  static const minLength = Duration(seconds: 10);
  static const maxLength = Duration(seconds: 40);

  @override
  ConsumerState<RecordVoicePage> createState() => _RecordVoicePageState();
}

enum _Step { consent, prepare, read }

class _RecordVoicePageState extends ConsumerState<RecordVoicePage>
    with RecorderHost {
  @override
  Duration get recordingMin => RecordVoicePage.minLength;
  @override
  Duration get recordingMax => RecordVoicePage.maxLength;

  final _name = TextEditingController();
  _Step _step = _Step.consent;
  String _language = 'zh-CN';
  bool _agreed = false;
  bool _named = false;
  bool _uploading = false;

  /// Why the last upload failed.
  Object? _failure;
  bool _limitReached = false;

  /// What plays the take back.
  RecordingSource? _source;

  @override
  void initState() {
    super.initState();
    recorder.addListener(_syncSource);
  }

  @override
  void dispose() {
    recorder.removeListener(_syncSource);
    _source?.dispose();
    _name.dispose();
    super.dispose();
  }

  void _syncSource() {
    final recording = recorder.recording;
    if (recording != null) {
      _source ??= ref.read(recordingSourceProvider)(recording);
    } else {
      _source?.dispose();
      _source = null;
    }
  }

  void _leave() =>
      context.canPop() ? context.pop() : context.go(ToyPaths.voices);

  Future<void> _back() async {
    if (_uploading) {
      final strings = VoicesStrings.of(context);
      final leave = await showConfirmDialog(
        context,
        title: strings.exitTitle,
        message: strings.exitMessage,
        confirmLabel: strings.exit,
      );
      if (leave && mounted) _leave();
      return;
    }
    if (_step == _Step.read) {
      if (recorder.phase != RecorderPhase.idle) discardRecording();
      setState(() => _step = _Step.prepare);
    } else {
      setState(() => _step = _Step.consent);
    }
  }

  Future<void> _start() async {
    await startRecording();
    if (mounted && recorder.phase == RecorderPhase.recording) {
      setState(() => _step = _Step.read);
    }
  }

  Future<void> _upload() async {
    final recording = recorder.recording;
    if (recording == null || _uploading) return;
    unawaited(ref.read(clipPlayerProvider.notifier).stop());
    final strings = VoicesStrings.of(context);
    final uncertain = CoreStrings.of(context).resultUncertain;
    final overlay = Overlay.of(context, rootOverlay: true);
    final repository = ref.read(voicesRepositoryProvider);
    setState(() => _uploading = true);
    try {
      await repository.clone(
        recording: recording,
        name: _name.text.trim(),
        language: _language,
        consent: _agreed,
      );
      if (!mounted) return;
      recorder.discard();
      showMessageOn(overlay, strings.started);
      _leave();
    } on ApiException catch (error) {
      if (!mounted) return;
      recorder.discard();
      if (error.outcomeUnknown) {
        // It may have arrived: the list tells.
        showMessageOn(overlay, uncertain);
        _leave();
        return;
      }
      if (error.matches(ErrorCode.appFeatureDisabled)) {
        unawaited(ref.read(brandProvider.notifier).refresh());
      }
      setState(() {
        _uploading = false;
        if (error.matches(ErrorCode.voiceLimitReached)) {
          _limitReached = true;
        } else {
          _failure = error;
        }
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final strings = VoicesStrings.of(context);
    final brand = ref.watch(brandProvider);
    final voices = ref.watch(clonedVoicesProvider);
    final used = voices.value
        ?.where((voice) => voice.status != VoiceStatus.failed)
        .length;
    if (!_named && voices.value != null) {
      _named = true;
      _name.text = strings.defaultName(voices.value!.length + 1);
      _language = Localizations.localeOf(context).languageCode == 'zh'
          ? 'zh-CN'
          : 'en-US';
    }

    Widget? bottom;
    final Widget body;
    if (_failure case final failure?) {
      body = ResultView(
        icon: AppIcons.alert,
        tone: IconTone.orange,
        title: strings.failedTitle,
        message:
            failure is ApiException &&
                failure.matches(ErrorCode.appFeatureDisabled)
            ? strings.off
            : errorMessage(context, failure),
        actions: [
          AppButton(
            label: RecorderStrings.of(context).again,
            onPressed: () => setState(() {
              _failure = null;
              _step = _Step.prepare;
            }),
          ),
          TextLink(label: strings.later, onPressed: _leave),
        ],
      );
    } else if (!brand.has(BrandFeature.voiceClone)) {
      body = MessageView(icon: AppIcons.mic, message: strings.off);
    } else if (used == null) {
      body = voices.hasError && !voices.isLoading
          ? ErrorView(onRetry: () => ref.invalidate(clonedVoicesProvider))
          : const LoadingView();
    } else if (_limitReached || used >= brand.voiceCloneLimit) {
      body = MessageView(
        icon: AppIcons.mic,
        message: brand.voiceCloneLimit == 0
            ? strings.cannotRecord
            : strings.full,
        actionLabel: strings.understood,
        onAction: _leave,
      );
    } else {
      switch (_step) {
        case _Step.consent:
          body = _consent(brand);
          bottom = AppButton(
            label: strings.next,
            onPressed: _agreed && _name.text.trim().isNotEmpty
                ? () {
                    FocusScope.of(context).unfocus();
                    setState(() => _step = _Step.prepare);
                  }
                : null,
          );
        case _Step.prepare:
          body = _prepare();
          bottom = RecordButtons(
            recorder: recorder,
            onStart: _start,
            onAgain: discardRecording,
          );
        case _Step.read:
          body = _read();
          bottom = recorder.phase == RecorderPhase.recorded
              ? Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    AppButton(
                      label: strings.upload,
                      busy: _uploading,
                      onPressed: () => unawaited(_upload()),
                    ),
                    TextLink(
                      label: RecorderStrings.of(context).again,
                      onPressed: _uploading ? null : discardRecording,
                    ),
                  ],
                )
              : RecordButtons(
                  recorder: recorder,
                  onStart: _start,
                  onAgain: discardRecording,
                );
      }
    }

    final stepping = _failure == null && (_uploading || _step != _Step.consent);
    return PopScope(
      canPop: !stepping,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop) unawaited(_back());
      },
      child: AppScaffold(
        halo: AppHalo.violet,
        header: SubPageBar(title: strings.recordTitle),
        body: body,
        bottom: bottom,
      ),
    );
  }

  Widget _consent(BrandConfig brand) {
    final strings = VoicesStrings.of(context);
    final privacy = brand.privacyUrl;
    return ListView(
      keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
      padding: const EdgeInsets.only(top: AppSpacing.m, bottom: AppSpacing.xxl),
      children: [
        AppCard(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(strings.noticeTitle, style: context.text.row),
              const SizedBox(height: AppSpacing.xxs),
              Text(strings.notice, style: context.text.regular),
              if (privacy != null && privacy.isNotEmpty)
                TextLink(
                  label: CoreStrings.of(context).privacy,
                  onPressed: () => unawaited(openWebPage(privacy)),
                ),
            ],
          ),
        ),
        LabeledField(
          label: strings.name,
          controller: _name,
          maxLength: 16,
          textInputAction: TextInputAction.done,
          onChanged: (_) => setState(() {}),
        ),
        Padding(
          padding: const EdgeInsets.fromLTRB(
            AppSpacing.note,
            AppSpacing.l,
            AppSpacing.note,
            AppSpacing.xs,
          ),
          child: Text(strings.language, style: context.text.small),
        ),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: AppSpacing.page),
          child: SegmentedControl<String>(
            segments: const {'zh-CN': '中文', 'en-US': 'English'},
            selected: _language,
            onChanged: (value) => setState(() => _language = value),
          ),
        ),
        const SizedBox(height: AppSpacing.s),
        CheckRow(
          label: strings.consent,
          value: _agreed,
          onChanged: (value) => setState(() => _agreed = value),
        ),
      ],
    );
  }

  Widget _prepare() {
    final strings = VoicesStrings.of(context);
    Widget card(String title, String message) => AppCard(
      margin: const EdgeInsets.fromLTRB(
        AppSpacing.page,
        AppSpacing.m,
        AppSpacing.page,
        0,
      ),
      child: SizedBox(
        width: double.infinity,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(title, style: context.text.row),
            const SizedBox(height: AppSpacing.xxs),
            Text(message, style: context.text.regular),
          ],
        ),
      ),
    );

    return ListView(
      padding: const EdgeInsets.only(bottom: AppSpacing.xxl),
      children: [
        const SizedBox(height: AppSpacing.l),
        const Center(
          child: IconCircle(AppIcons.mic, tone: IconTone.green, size: 72),
        ),
        const SizedBox(height: AppSpacing.s),
        card(strings.howTitle, strings.how),
        card(strings.microphoneTitle, strings.microphone),
      ],
    );
  }

  Widget _read() {
    final strings = VoicesStrings.of(context);
    final recording = recorder.recording;
    final source = _source;
    // The passage is in the language being recorded, not the interface's.
    final passage = VoicesStrings.all
        .resolve(Locale(_language.split('-').first))
        .passage;
    return ListView(
      padding: const EdgeInsets.only(bottom: AppSpacing.xxl),
      children: [
        Padding(
          padding: const EdgeInsets.symmetric(
            horizontal: AppSpacing.note,
            vertical: AppSpacing.s,
          ),
          child: Text(strings.readAloud, style: context.text.small),
        ),
        ReadingCard(
          text: passage,
          recorder: recorder,
          uploading: _uploading,
          uploadingLabel: strings.uploading,
        ),
        if (recording != null && source != null && !_uploading) ...[
          const SizedBox(height: AppSpacing.m),
          GroupCard(
            children: [
              ListRow(
                icon: AppIcons.mic,
                tone: IconTone.green,
                title: strings.recorded(recording.length.inSeconds),
                trailingAction: true,
                trailing: ClipPlayButton(
                  id: 'recording',
                  source: source.uri,
                  playLabel: strings.listen,
                  stopLabel: strings.stop,
                  failureMessage: strings.cannotPlay,
                ),
              ),
            ],
          ),
        ],
      ],
    );
  }
}
