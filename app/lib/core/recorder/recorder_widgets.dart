import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../i18n/formats.dart';
import '../theme/tokens.dart';
import '../widgets/buttons.dart';
import '../widgets/cards.dart';
import 'recorder_controller.dart';
import 'recorder_engine.dart';
import 'recorder_strings.dart';

/// The text to read aloud, the level of the microphone and the time recorded.
class ReadingCard extends StatelessWidget {
  const ReadingCard({
    required this.text,
    required this.recorder,
    this.uploading = false,
    this.uploadingLabel,
    super.key,
  });

  final String text;
  final RecorderController recorder;

  /// Shows an indeterminate bar and [uploadingLabel] instead of the level.
  final bool uploading;
  final String? uploadingLabel;

  @override
  Widget build(BuildContext context) {
    final colors = context.colors;
    final formats = AppFormats.of(context);
    final elapsed = recorder.recording?.length ?? recorder.elapsed;
    return AppCard(
      padding: const EdgeInsets.all(20),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(text, style: context.text.section.copyWith(height: 1.7)),
          const SizedBox(height: 20),
          ExcludeSemantics(
            child: ClipRRect(
              borderRadius: BorderRadius.circular(AppRadii.bar),
              child: SizedBox(
                height: 6,
                child: uploading
                    ? LinearProgressIndicator(
                        color: colors.primary,
                        backgroundColor: colors.roundOff,
                      )
                    : ColoredBox(
                        color: colors.roundOff,
                        child: Align(
                          alignment: AlignmentDirectional.centerStart,
                          child: FractionallySizedBox(
                            widthFactor:
                                recorder.phase == RecorderPhase.recording
                                ? recorder.level
                                : 0,
                            heightFactor: 1,
                            child: ColoredBox(color: colors.primary),
                          ),
                        ),
                      ),
              ),
            ),
          ),
          const SizedBox(height: 10),
          Text(
            uploading
                ? uploadingLabel ?? ''
                : RecorderStrings.of(context).progress(
                    formats.number(elapsed.inSeconds),
                    formats.number(recorder.max.inSeconds),
                  ),
            style: context.text.small,
            textAlign: TextAlign.center,
          ),
        ],
      ),
    );
  }
}

/// The buttons of a page recording one text: "start" while idle, then
/// "finished" and "record again".
class RecordButtons extends ConsumerWidget {
  const RecordButtons({
    required this.recorder,
    required this.onStart,
    required this.onAgain,
    this.againLabel,
    super.key,
  });

  final RecorderController recorder;
  final Future<void> Function() onStart;
  final VoidCallback onAgain;

  /// Instead of "record again".
  final String? againLabel;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final strings = RecorderStrings.of(context);
    final phase = recorder.phase;
    final active =
        phase == RecorderPhase.recording || phase == RecorderPhase.finishing;
    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        if (active && !recorder.longEnough)
          Text(
            strings.shortest(
              AppFormats.of(context).number(recorder.min.inSeconds),
            ),
            style: context.text.small,
            textAlign: TextAlign.center,
          ),
        if (active) ...[
          AppButton(
            label: strings.finish,
            busy: phase == RecorderPhase.finishing,
            onPressed: recorder.longEnough
                ? () => unawaited(recorder.finish())
                : null,
          ),
          TextLink(label: againLabel ?? strings.again, onPressed: onAgain),
        ] else
          AppButton(
            label: strings.start,
            busy: phase == RecorderPhase.starting,
            onPressed: () => unawaited(onStart()),
          ),
        if (recorder.permissionRefused && !active)
          TextLink(
            label: strings.openSettings,
            onPressed: () => unawaited(ref.read(openAppSettingsProvider)()),
          ),
      ],
    );
  }
}
