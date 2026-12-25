import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../../core/api/api.dart';
import '../../../../core/brand/brand_config.dart';
import '../../../../core/brand/brand_controller.dart';
import '../../../../core/errors/error_messages.dart';
import '../../../../core/i18n/core_strings.dart';
import '../../../../core/recorder/recorder_controller.dart';
import '../../../../core/recorder/recorder_host.dart';
import '../../../../core/recorder/recorder_strings.dart';
import '../../../../core/recorder/recorder_widgets.dart';
import '../../../../core/recorder/recording.dart';
import '../../../../core/theme/tokens.dart';
import '../../../../core/widgets/app_icons.dart';
import '../../../../core/widgets/app_scaffold.dart';
import '../../../../core/widgets/buttons.dart';
import '../../../../core/widgets/cards.dart';
import '../../../../core/widgets/controls.dart';
import '../../../../core/widgets/message_view.dart';
import '../../../../core/widgets/overlays.dart';
import '../../toy_paths.dart';
import '../data/members_repository_provider.dart';
import '../members_strings.dart';

/// Enrols a member's voice: their consent, three sentences read on this phone,
/// and the upload. The recordings live only in this page.
class EnrolPage extends ConsumerStatefulWidget {
  const EnrolPage(this.memberId, {super.key});

  final String memberId;

  static const minLength = Duration(seconds: 2);
  static const maxLength = Duration(seconds: 10);

  @override
  ConsumerState<EnrolPage> createState() => _EnrolPageState();
}

enum _Step { consent, record, uploading, done, failed }

class _EnrolPageState extends ConsumerState<EnrolPage> with RecorderHost {
  @override
  Duration get recordingMin => EnrolPage.minLength;
  @override
  Duration get recordingMax => EnrolPage.maxLength;

  _Step _step = _Step.consent;
  bool _agreed = false;
  final List<Recording> _takes = [];
  Object? _failure;

  @override
  void initState() {
    super.initState();
    recorder.addListener(_keep);
  }

  @override
  void dispose() {
    recorder.removeListener(_keep);
    _takes.clear();
    super.dispose();
  }

  /// Moves a finished sentence to the takes, and uploads after the last one.
  void _keep() {
    final recording = recorder.recording;
    if (recording == null || !mounted) return;
    _takes.add(recording);
    recorder.discard();
    if (_takes.length >= MembersStrings.of(context).sentences.length) {
      unawaited(_upload());
    }
  }

  void _leave() => context.canPop()
      ? context.pop()
      : context.go(ToyPaths.member(widget.memberId));

  Future<void> _upload() async {
    final uncertain = CoreStrings.of(context).resultUncertain;
    final overlay = Overlay.of(context, rootOverlay: true);
    final repository = ref.read(membersRepositoryProvider);
    setState(() => _step = _Step.uploading);
    try {
      await repository.enrol(
        widget.memberId,
        recordings: List.of(_takes),
        consent: _agreed,
      );
      if (!mounted) return;
      setState(() {
        _takes.clear();
        _step = _Step.done;
      });
    } on ApiException catch (error) {
      if (!mounted) return;
      _takes.clear();
      if (error.outcomeUnknown) {
        // It may have been saved: the member's page tells.
        showMessageOn(overlay, uncertain);
        _leave();
        return;
      }
      if (error.matches(ErrorCode.appFeatureDisabled)) {
        unawaited(ref.read(brandProvider.notifier).refresh());
      }
      setState(() {
        _failure = error;
        _step = _Step.failed;
      });
    }
  }

  /// Consent is asked for again at every attempt.
  void _again() => setState(() {
    _failure = null;
    _agreed = false;
    _step = _Step.consent;
  });

  Future<void> _back() async {
    final strings = MembersStrings.of(context);
    final recorded = _takes.length;
    final busy = recorder.phase != RecorderPhase.idle;
    if (recorded > 0 || busy || _step == _Step.uploading) {
      final leave = await showConfirmDialog(
        context,
        title: strings.exitTitle,
        message: strings.exitMessage,
        confirmLabel: strings.exit,
      );
      if (leave && mounted) _leave();
    } else {
      setState(() => _step = _Step.consent);
    }
  }

  @override
  Widget build(BuildContext context) {
    final strings = MembersStrings.of(context);
    final members = ref.watch(membersProvider);
    final member = members.value
        ?.where((member) => member.id == widget.memberId)
        .firstOrNull;
    final enabled = ref.watch(brandProvider).has(BrandFeature.voiceprint);

    Widget? bottom;
    final Widget body;
    if (_step == _Step.done) {
      body = ResultView(
        icon: AppIcons.shield,
        tone: IconTone.green,
        title: strings.done,
        actions: [
          AppButton(label: CoreStrings.of(context).done, onPressed: _leave),
        ],
      );
    } else if (_step == _Step.failed) {
      final failure = _failure!;
      body = ResultView(
        icon: AppIcons.alert,
        tone: IconTone.orange,
        title: strings.failed,
        message:
            failure is ApiException &&
                (failure.matches(ErrorCode.voiceprintUnavailable) ||
                    failure.matches(ErrorCode.appFeatureDisabled))
            ? strings.unavailable
            : errorMessage(context, failure),
        actions: [
          AppButton(
            label: RecorderStrings.of(context).again,
            onPressed: _again,
          ),
        ],
      );
    } else if (member == null) {
      body = switch (members) {
        AsyncValue(value: _?, isLoading: false) => MessageView(
          icon: AppIcons.user,
          message: errorMessage(
            context,
            ApiException.known(ErrorCode.memberNotFound, 404),
          ),
        ),
        AsyncValue(error: _?, isLoading: false) => ErrorView(
          onRetry: () => ref.invalidate(membersProvider),
        ),
        _ => const LoadingView(),
      };
    } else if (!enabled) {
      body = MessageView(icon: AppIcons.mic, message: strings.unavailable);
    } else {
      switch (_step) {
        case _Step.consent:
          body = _consent(member);
          bottom = AppButton(
            label: strings.agreeContinue,
            onPressed: _agreed
                ? () => setState(() => _step = _Step.record)
                : null,
          );
        case _Step.record:
          body = _record(member);
          bottom = RecordButtons(
            recorder: recorder,
            onStart: startRecording,
            onAgain: discardRecording,
            againLabel: strings.redo,
          );
        case _Step.uploading || _Step.done || _Step.failed:
          body = Column(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              const LoadingView(),
              Text(strings.processing, style: context.text.body),
            ],
          );
      }
    }

    final leaving = _step == _Step.record || _step == _Step.uploading;
    return PopScope(
      canPop: !leaving,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop) unawaited(_back());
      },
      child: AppScaffold(
        halo: AppHalo.violet,
        header: SubPageBar(title: strings.enrolTitle),
        body: body,
        bottom: bottom,
      ),
    );
  }

  Widget _card(String? title, String message) => AppCard(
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
          if (title != null) ...[
            Text(title, style: context.text.row),
            const SizedBox(height: AppSpacing.xxs),
          ],
          Text(message, style: context.text.regular),
        ],
      ),
    ),
  );

  Widget _consent(Member member) {
    final strings = MembersStrings.of(context);
    final name = member.name;
    return ListView(
      padding: const EdgeInsets.only(bottom: AppSpacing.xxl),
      children: [
        Padding(
          padding: const EdgeInsets.symmetric(
            horizontal: AppSpacing.note,
            vertical: AppSpacing.xs,
          ),
          child: Text(strings.consentFor(name), style: context.text.small),
        ),
        _card(strings.whatTitle, strings.what(name)),
        _card(strings.purposeTitle, strings.purpose),
        _card(strings.afterTitle, strings.after(name)),
        _card(strings.mistakesTitle, strings.mistakes),
        _card(strings.removalTitle, strings.removal),
        const SizedBox(height: AppSpacing.s),
        CheckRow(
          label: member.role == MemberRole.child
              ? strings.consentChild
              : strings.consentAdult(name),
          value: _agreed,
          onChanged: (value) => setState(() => _agreed = value),
        ),
      ],
    );
  }

  Widget _record(Member member) {
    final strings = MembersStrings.of(context);
    final sentences = strings.sentences;
    final index = _takes.length.clamp(0, sentences.length - 1);
    return ListView(
      padding: const EdgeInsets.only(bottom: AppSpacing.xxl),
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(
            AppSpacing.page,
            AppSpacing.s,
            AppSpacing.page,
            AppSpacing.m,
          ),
          child: Column(
            children: [
              Text(
                strings.readPrompt(member.name),
                style: context.text.section,
                textAlign: TextAlign.center,
              ),
              const SizedBox(height: AppSpacing.xxs),
              Text(
                strings.sentenceOf(index + 1, sentences.length),
                style: context.text.small,
              ),
            ],
          ),
        ),
        ReadingCard(text: sentences[index], recorder: recorder),
        _card(null, strings.quiet(member.name)),
        _card(null, strings.microphone),
      ],
    );
  }
}
