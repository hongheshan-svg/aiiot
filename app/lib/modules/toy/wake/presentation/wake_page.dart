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

/// The wake word of one toy: how easily it wakes, and the two consents.
class WakePage extends ConsumerStatefulWidget {
  const WakePage(this.deviceId, {super.key});

  final String deviceId;

  @override
  ConsumerState<WakePage> createState() => _WakePageState();
}

class _WakePageState extends ConsumerState<WakePage> {
  bool _busy = false;

  /// The level being saved, to show it chosen at once.
  String? _saving;

  String get _id => widget.deviceId;

  WakeController get _controller => ref.read(wakeProvider(_id).notifier);

  @override
  void initState() {
    super.initState();
    // The number of recordings and the provider may have changed since the
    // toy's page read them.
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted && ref.read(wakeProvider(_id)).hasValue) {
        unawaited(_reload());
      }
    });
  }

  Future<void> _reload() async {
    try {
      await _controller.refresh();
    } on ApiException catch (error) {
      if (mounted) showError(context, error);
    }
  }

  /// Runs a change and says [done]. After a failure, shows what the server has.
  Future<void> _change(Future<void> Function() action, String done) async {
    if (_busy) return;
    final uncertain = CoreStrings.of(context).resultUncertain;
    final overlay = Overlay.of(context, rootOverlay: true);
    setState(() => _busy = true);
    try {
      await action();
      showMessageOn(overlay, done);
    } on ApiException catch (error) {
      if (mounted) {
        showMessage(
          context,
          error.outcomeUnknown ? uncertain : errorMessage(context, error),
        );
        try {
          await _controller.refresh();
        } on ApiException {
          // Still unreachable; the message has said what happened.
        }
      }
    } finally {
      if (mounted) {
        setState(() {
          _busy = false;
          _saving = null;
        });
      }
    }
  }

  Future<void> _setSensitivity(String? level) {
    final saved = WakeStrings.of(context).saved;
    final controller = _controller;
    setState(() => _saving = level);
    return _change(() => controller.setSensitivity(level), saved);
  }

  Future<void> _turnOff(WakeConsentKind kind, {int count = 0}) {
    final strings = WakeStrings.of(context);
    final formats = AppFormats.of(context);
    final controller = _controller;
    return _change(
      () => controller.revoke(kind),
      kind == WakeConsentKind.check
          ? strings.checkOff
          : strings.recordingOff(count == 0 ? null : formats.number(count)),
    );
  }

  /// For recordings left behind by a consent that no longer counts.
  Future<void> _delete() async {
    final strings = WakeStrings.of(context);
    final confirmed = await showConfirmDialog(
      context,
      title: strings.deleteTitle,
      message: strings.deleteMessage,
      confirmLabel: strings.deleteConfirm,
      destructive: true,
    );
    if (!confirmed || !mounted) return;
    final controller = _controller;
    await _change(
      () => controller.revoke(WakeConsentKind.recording),
      strings.deleted,
    );
  }

  void _ask(WakeConsentKind kind) =>
      unawaited(context.push(ToyPaths.wakeConsent(_id, kind.name)));

  @override
  Widget build(BuildContext context) {
    final strings = WakeStrings.of(context);
    final device = ref.watch(deviceProvider(_id));
    final wake = ref.watch(wakeProvider(_id));
    final Widget body;
    if (device.value != null && wake.value != null) {
      body = _content(
        wake.value!,
        owner: device.value!.bindingRole == BindingRole.owner,
      );
    } else if (wake.hasValue && !wake.isLoading) {
      body = MessageView(
        message: errorMessage(
          context,
          ApiException.known(ErrorCode.wakeWordUnsupported, 409),
        ),
      );
    } else if ((device.hasError && !device.isLoading) ||
        (wake.hasError && !wake.isLoading)) {
      body = ErrorView(
        onRetry: () {
          ref.invalidate(deviceProvider(_id));
          ref.invalidate(wakeProvider(_id));
        },
      );
    } else {
      body = const LoadingView();
    }
    return AppScaffold(
      header: SubPageBar(title: strings.title),
      body: body,
    );
  }

  Widget _note(String message) => Padding(
    padding: const EdgeInsets.symmetric(
      horizontal: AppSpacing.note,
      vertical: AppSpacing.s,
    ),
    child: Text(message, style: context.text.small),
  );

  Widget _content(DeviceWakeWord wake, {required bool owner}) {
    final strings = WakeStrings.of(context);
    final current = _saving ?? wake.sensitivity.toJson();

    Widget level(String value, String name, String help) => ListRow(
      key: Key('wake.level.$value'),
      title: value == wake.default2.toJson() ? strings.withDefault(name) : name,
      subtitle: help,
      selected: value == current,
      onTap: owner && !_busy && value != current
          ? () => unawaited(_setSensitivity(value))
          : null,
    );

    return AppRefresh(
      onRefresh: _reload,
      child: ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        padding: const EdgeInsets.only(
          top: AppSpacing.m,
          bottom: AppSpacing.xxl,
        ),
        children: [
          GroupCard(
            dividerIndent: AppSpacing.ml,
            children: [
              ListRow(
                key: const Key('wake.phrase'),
                title: strings.wakeWord,
                subtitle: wake.phrase ?? strings.builtIn,
              ),
            ],
          ),
          _note(strings.sensitivity),
          GroupCard(
            dividerIndent: AppSpacing.ml,
            children: [
              level('low', strings.low, strings.lowHelp),
              level('medium', strings.medium, strings.mediumHelp),
              level('high', strings.high, strings.highHelp),
            ],
          ),
          if (owner && wake.chosen != null)
            Center(
              child: TextLink(
                key: const Key('wake.useDefault'),
                label: strings.useDefault,
                onPressed: _busy
                    ? null
                    : () => unawaited(_setSensitivity(null)),
              ),
            ),
          if (!wake.appliedToDevice) ...[
            const SizedBox(height: AppSpacing.m),
            NoticeCard(
              key: const Key('wake.notApplied'),
              title: strings.notAppliedTitle,
              message: strings.notApplied,
            ),
          ],
          // Consents are the owner's: others are told nothing of them.
          if (owner) ...[
            ?_checkCard(wake.secondCheck),
            ?_recordingCard(wake.recording),
          ] else
            _note(strings.ownerNote),
        ],
      ),
    );
  }

  Widget _card({
    required Key key,
    required String title,
    required bool on,
    required bool canSwitch,
    required ValueChanged<bool> onChanged,
    required List<Widget> children,
  }) => Padding(
    padding: const EdgeInsets.only(top: AppSpacing.l),
    child: AppCard(
      key: key,
      padding: const EdgeInsets.only(bottom: AppSpacing.m),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          // A switch that could do neither is left out.
          ListRow(
            title: title,
            trailing: canSwitch
                ? AppSwitch(value: on, onChanged: _busy ? null : onChanged)
                : null,
          ),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: AppSpacing.ml),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              spacing: AppSpacing.xs,
              children: children,
            ),
          ),
        ],
      ),
    ),
  );

  Widget _text(String text) => Text(text, style: context.text.regular);

  Widget _warning(String text) => Semantics(
    liveRegion: true,
    child: Text(
      text,
      style: context.text.regular.copyWith(color: context.colors.warning),
    ),
  );

  /// Null when there is nothing to offer and nothing to withdraw.
  Widget? _checkCard(WakeCheck check) {
    final strings = WakeStrings.of(context);
    final version = check.version;
    final offered =
        check.available &&
        version != null &&
        ref
                .watch(wakeConsentTextsProvider)
                .of(
                  WakeConsentKind.check,
                  version,
                  Localizations.localeOf(context).languageCode,
                ) !=
            null;
    final lapsed = check.state == WakeCheckState.lapsed;
    if (!offered && !check.granted && !lapsed) return null;
    return _card(
      key: const Key('wake.check'),
      title: strings.checkTitle,
      on: check.granted,
      canSwitch: offered || check.granted,
      onChanged: (on) => on
          ? _ask(WakeConsentKind.check)
          : unawaited(_turnOff(WakeConsentKind.check)),
      children: [
        _text(strings.checkPurpose(check.providerName)),
        if (!check.keptByPlatform) _text(strings.checkNotKept),
        _text(strings.checkAgainNote),
        if (lapsed)
          _warning(
            [
              check.lapsedReason == WakeCheckLapsedReason.providerChanged
                  ? strings.checkProviderLapsed
                  : strings.checkTextLapsed,
              if (offered) strings.agreeAgain,
            ].join(' '),
          ),
        if (check.granted && !check.available) _warning(strings.checkNotInUse),
        // It would count again if what changed changed back.
        if (lapsed)
          AppButton(
            key: const Key('wake.withdraw'),
            label: strings.withdraw,
            kind: AppButtonKind.dangerText,
            onPressed: _busy
                ? null
                : () => unawaited(_turnOff(WakeConsentKind.check)),
          ),
      ],
    );
  }

  Widget? _recordingCard(WakeRecording recording) {
    final strings = WakeStrings.of(context);
    final formats = AppFormats.of(context);
    final version = recording.version;
    final offered =
        recording.available &&
        version != null &&
        ref
                .watch(wakeConsentTextsProvider)
                .of(
                  WakeConsentKind.recording,
                  version,
                  Localizations.localeOf(context).languageCode,
                ) !=
            null;
    final count = recording.count;
    final lapsed = recording.state == WakeRecordingState.lapsed;
    if (!offered && !recording.granted && !lapsed && count == 0) return null;
    final earlier = recording.earlierCount;
    return _card(
      key: const Key('wake.recording'),
      title: strings.recordingTitle,
      on: recording.granted,
      canSwitch: offered || recording.granted,
      onChanged: (on) => on
          ? _ask(WakeConsentKind.recording)
          : unawaited(_turnOff(WakeConsentKind.recording, count: count)),
      children: [
        _text(strings.recordingWhat),
        _text(
          strings.recordingKept(
            recording.retentionDays,
            formats.number(recording.retentionDays),
          ),
        ),
        _text(strings.recordingRevoke),
        Text(
          strings.recordingCount(formats.number(count)),
          style: context.text.row,
        ),
        if (lapsed) _warning(strings.recordingLapsed),
        if (earlier > 0 && !recording.earlierCovered)
          _text(strings.recordingEarlier(formats.number(earlier))),
        if (!recording.available) _text(strings.recordingClosed),
        if (!recording.granted && count > 0)
          AppButton(
            key: const Key('wake.delete'),
            label: strings.deleteRecordings,
            kind: AppButtonKind.dangerText,
            onPressed: _busy ? null : () => unawaited(_delete()),
          ),
      ],
    );
  }
}
