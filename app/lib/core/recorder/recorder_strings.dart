import 'package:flutter/widgets.dart';

import '../i18n/strings.dart';

/// Texts of the recorder, shared by voice cloning and voiceprint enrolment.
abstract class RecorderStrings {
  const RecorderStrings();

  static const all = Strings<RecorderStrings>({
    'zh': _RecorderStringsZh(),
    'en': _RecorderStringsEn(),
  });

  static RecorderStrings of(BuildContext context) => all.of(context);

  String get start;
  String get finish;
  String get again;
  String get discarded;
  String get permissionDenied;
  String get openSettings;
  String get interrupted;
  String get tooLong;
  String get unavailable;
  String get started;
  String get stopped;
  String get preparing;

  /// Both already formatted numbers of seconds.
  String progress(String elapsed, String max);
  String shortest(String min);
}

class _RecorderStringsZh extends RecorderStrings {
  const _RecorderStringsZh();

  @override
  String get start => '开始录音';
  @override
  String get finish => '读完了';
  @override
  String get again => '重新录';
  @override
  String get discarded => '这段录音已丢弃';
  @override
  String get permissionDenied => '没有麦克风权限，不能录音';
  @override
  String get openSettings => '去系统设置打开麦克风';
  @override
  String get interrupted => '录音已停止，请重新录';
  @override
  String get tooLong => '时间到了，请重新录';
  @override
  String get unavailable => '现在不能录音，请稍后再试';
  @override
  String get started => '开始录音了';
  @override
  String get stopped => '录音结束了';
  @override
  String get preparing => '正在准备';
  @override
  String progress(String elapsed, String max) => '已录 $elapsed 秒 / 最多 $max 秒';
  @override
  String shortest(String min) => '至少要读 $min 秒';
}

class _RecorderStringsEn extends RecorderStrings {
  const _RecorderStringsEn();

  @override
  String get start => 'Start recording';
  @override
  String get finish => "I've finished";
  @override
  String get again => 'Record again';
  @override
  String get discarded => 'Recording discarded';
  @override
  String get permissionDenied => "Can't record without microphone access";
  @override
  String get openSettings => 'Allow the microphone in Settings';
  @override
  String get interrupted => 'Recording stopped. Please record it again.';
  @override
  String get tooLong => "Time's up. Please record it again.";
  @override
  String get unavailable => "Can't record right now. Try again later.";
  @override
  String get started => 'Recording started';
  @override
  String get stopped => 'Recording finished';
  @override
  String get preparing => 'Getting ready';
  @override
  String progress(String elapsed, String max) => '$elapsed s of $max s at most';
  @override
  String shortest(String min) => 'Read for at least $min s';
}
