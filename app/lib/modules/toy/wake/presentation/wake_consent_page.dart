import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../../core/api/api.dart';
import '../../../../core/errors/error_messages.dart';
import '../../../../core/i18n/core_strings.dart';
import '../../../../core/i18n/formats.dart';
import '../../../../core/theme/tokens.dart';
import '../../../../core/widgets/app_scaffold.dart';
import '../../../../core/widgets/buttons.dart';
import '../../../../core/widgets/cards.dart';
import '../../../../core/widgets/controls.dart';
import '../../../../core/widgets/message_view.dart';
import '../../../../core/widgets/overlays.dart';
import '../../../../features/devices/presentation/device_controllers.dart';
import '../../toy_paths.dart';
import '../consent_texts.dart';
import '../data/wake_providers.dart';
import '../domain/wake_repository.dart';
import '../wake_strings.dart';

/// The confirmation of one consent: what it is, its form, and the two answers.
class WakeConsentPage extends ConsumerStatefulWidget {
  const WakeConsentPage(this.deviceId, this.kind, {super.key});

  final String deviceId;
  final WakeConsentKind kind;

  @override
  ConsumerState<WakeConsentPage> createState() => _WakeConsentPageState();
}

class _WakeConsentPageState extends ConsumerState<WakeConsentPage> {
  bool _busy = false;

  /// The version for which earlier recordings were ticked: another text starts
  /// unticked.
  String? _includeFor;

  String get _id => widget.deviceId;
  bool get _recording => widget.kind == WakeConsentKind.recording;

  void _leave() =>
      context.canPop() ? context.pop() : context.go(ToyPaths.wake(_id));

  Future<void> _agree(
    String version, {
    required String? provider,
    required bool include,
  }) async {
    if (_busy) return;
    final strings = WakeStrings.of(context);
    final uncertain = CoreStrings.of(context).resultUncertain;
    final overlay = Overlay.of(context, rootOverlay: true);
    final controller = ref.read(wakeProvider(_id).notifier);
    setState(() => _busy = true);
    try {
      await controller.grant(
        widget.kind,
        version: version,
        provider: provider,
        includeEarlier: include,
      );
      showMessageOn(overlay, strings.turnedOn);
      if (mounted) _leave();
      return;
    } on ApiException catch (error) {
      if (!mounted) return;
      final outdated =
          error.matches(ErrorCode.wakeCheckConsentOutdated) ||
          error.matches(ErrorCode.wakeRecordingConsentOutdated);
      showMessage(
        context,
        outdated
            ? strings.textChanged
            : error.matches(ErrorCode.wakeCheckProviderChanged)
            ? strings.providerChanged
            : error.outcomeUnknown
            ? uncertain
            : errorMessage(context, error),
      );
      try {
        await controller.refresh();
      } on ApiException {
        // Still unreachable; the message has said what happened.
      }
      if (!mounted) return;
      setState(() => _busy = false);
      // What may have been saved is shown on the page before.
      if (error.outcomeUnknown) _leave();
    }
  }

  @override
  Widget build(BuildContext context) {
    final strings = WakeStrings.of(context);
    final device = ref.watch(deviceProvider(_id));
    final wake = ref.watch(wakeProvider(_id));
    final value = wake.value;
    final version = value == null
        ? null
        : _recording
        ? (value.recording.available ? value.recording.version : null)
        : (value.secondCheck.available ? value.secondCheck.version : null);
    final form = version == null
        ? null
        : ref
              .watch(wakeConsentTextsProvider)
              .of(
                widget.kind,
                version,
                Localizations.localeOf(context).languageCode,
              );

    final Widget body;
    Widget? bottom;
    if (value == null || device.value == null) {
      body =
          (wake.hasError && !wake.isLoading) ||
              (device.hasError && !device.isLoading)
          ? ErrorView(
              onRetry: () {
                ref.invalidate(deviceProvider(_id));
                ref.invalidate(wakeProvider(_id));
              },
            )
          : const LoadingView();
    } else if (form == null || device.value!.bindingRole != BindingRole.owner) {
      body = MessageView(message: strings.notOfferedNow);
    } else {
      final include = _includeFor == version;
      final earlier = _recording ? value.recording.earlierCount : 0;
      final check = value.secondCheck;
      body = ListView(
        padding: const EdgeInsets.only(
          top: AppSpacing.m,
          bottom: AppSpacing.xxl,
        ),
        children: [
          _section(strings.explanationTitle, [
            if (_recording) ...[
              strings.recordingWhat,
              strings.recordingKept(
                value.recording.retentionDays,
                AppFormats.of(context).number(value.recording.retentionDays),
              ),
              strings.recordingRevoke,
            ] else ...[
              strings.checkPurpose(check.providerName),
              if (!check.keptByPlatform) strings.checkNotKept,
              strings.checkAgainNote,
            ],
          ]),
          const SizedBox(height: AppSpacing.m),
          _section(strings.formTitle, [form]),
          if (earlier > 0)
            Padding(
              padding: const EdgeInsets.all(AppSpacing.l),
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  RoundCheck(
                    key: const Key('wake.include'),
                    value: include,
                    semanticLabel: strings.includeEarlier(
                      AppFormats.of(context).number(earlier),
                    ),
                    onChanged: (on) =>
                        setState(() => _includeFor = on ? version : null),
                  ),
                  const SizedBox(width: AppSpacing.xs),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        ExcludeSemantics(
                          child: Text(
                            strings.includeEarlier(
                              AppFormats.of(context).number(earlier),
                            ),
                            style: context.text.regular,
                          ),
                        ),
                        Text(
                          strings.includeEarlierHelp,
                          style: context.text.small,
                        ),
                      ],
                    ),
                  ),
                ],
              ),
            ),
        ],
      );
      bottom = Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          AppButton(
            key: const Key('wake.agree'),
            label: strings.agree,
            busy: _busy,
            onPressed: () => unawaited(
              _agree(
                version!,
                // The one this page is showing.
                provider: _recording ? null : check.providerId,
                include: earlier > 0 && include,
              ),
            ),
          ),
          AppButton(
            key: const Key('wake.decline'),
            label: strings.decline,
            kind: AppButtonKind.quiet,
            onPressed: _busy ? null : _leave,
          ),
        ],
      );
    }
    return AppScaffold(
      header: SubPageBar(title: strings.consentTitle(_recording)),
      body: body,
      bottom: bottom,
    );
  }

  Widget _section(String title, List<String> paragraphs) => AppCard(
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      spacing: AppSpacing.s,
      children: [
        Text(title, style: context.text.row),
        for (final paragraph in paragraphs)
          Text(paragraph, style: context.text.regular),
      ],
    ),
  );
}
