import 'dart:async';

import 'package:flutter/scheduler.dart';
import 'package:flutter/semantics.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../audio/clip_player.dart';
import '../widgets/overlays.dart';
import 'recorder_controller.dart';
import 'recorder_engine.dart';
import 'recorder_strings.dart';

/// Ties a [RecorderController] to the page using it: what was recorded is
/// dropped when the page is left or covered and when the app is no longer in
/// front, and failures are reported to the user.
mixin RecorderHost<T extends ConsumerStatefulWidget> on ConsumerState<T> {
  /// The shortest and longest recording this page accepts.
  Duration get recordingMin;
  Duration get recordingMax;

  late final RecorderController recorder;
  late final AppLifecycleListener _lifecycle;
  RecorderPhase _announced = RecorderPhase.idle;

  @override
  void initState() {
    super.initState();
    recorder = RecorderController(
      engine: ref.read(recorderEngineProvider),
      min: recordingMin,
      max: recordingMax,
      onProblem: _report,
    )..addListener(_changed);
    _lifecycle = AppLifecycleListener(
      // A call or a system panel over the app. The permission prompt also
      // makes the app inactive, but recording has not begun then.
      onInactive: () {
        if (recorder.phase == RecorderPhase.recording) recorder.interrupt();
      },
      onHide: recorder.interrupt,
    );
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    // A dialog, a sheet or another page covers this one.
    if (ModalRoute.isCurrentOf(context) == false) {
      SchedulerBinding.instance.addPostFrameCallback((_) {
        if (mounted) recorder.interrupt();
      });
    }
  }

  @override
  void dispose() {
    _lifecycle.dispose();
    recorder
      ..removeListener(_changed)
      ..dispose();
    super.dispose();
  }

  /// Stops any playback, then records.
  Future<void> startRecording() async {
    unawaited(ref.read(clipPlayerProvider.notifier).stop());
    await recorder.start();
  }

  /// Drops the take and says so.
  void discardRecording() {
    unawaited(ref.read(clipPlayerProvider.notifier).stop());
    recorder.discard();
    showMessage(context, RecorderStrings.of(context).discarded);
  }

  void _changed() {
    if (!mounted) return;
    final phase = recorder.phase;
    if (phase != _announced) {
      final strings = RecorderStrings.of(context);
      final message = phase == RecorderPhase.recording
          ? strings.started
          : _announced == RecorderPhase.recording
          ? strings.stopped
          : null;
      _announced = phase;
      if (message != null) {
        unawaited(
          SemanticsService.sendAnnouncement(
            View.of(context),
            message,
            Directionality.of(context),
          ),
        );
      }
    }
    setState(() {});
  }

  void _report(RecorderProblem problem) {
    if (!mounted) return;
    final strings = RecorderStrings.of(context);
    showMessage(context, switch (problem) {
      RecorderProblem.permissionDenied => strings.permissionDenied,
      RecorderProblem.interrupted => strings.interrupted,
      RecorderProblem.tooLong => strings.tooLong,
      RecorderProblem.unavailable => strings.unavailable,
    });
  }
}
