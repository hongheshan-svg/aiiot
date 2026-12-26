// The words of the wake word pages.

import 'package:flutter/widgets.dart';

import '../../../core/i18n/strings.dart';

abstract class WakeStrings {
  const WakeStrings();

  static const all = Strings<WakeStrings>({'zh': _Zh(), 'en': _En()});

  static WakeStrings of(BuildContext context) => all.of(context);

  String get title;
  String get wakeWord;
  String get builtIn;
  String get sensitivity;
  String get low;
  String get medium;
  String get high;
  String get lowHelp;
  String get mediumHelp;
  String get highHelp;
  String withDefault(String level);
  String get useDefault;
  String get notAppliedTitle;
  String get notApplied;
  String get ownerNote;
  String get saved;

  String get checkTitle;
  String checkPurpose(String? provider);
  String get checkNotKept;
  String get checkAgainNote;
  String get checkTextLapsed;
  String get checkProviderLapsed;
  String get agreeAgain;
  String get withdraw;
  String get providerChanged;
  String get checkNotInUse;

  String get recordingTitle;
  String get recordingWhat;
  String recordingKept(int days, String formatted);
  String get recordingRevoke;
  String recordingCount(String count);
  String recordingEarlier(String count);
  String get recordingLapsed;
  String get recordingClosed;
  String get deleteRecordings;
  String get deleteTitle;
  String get deleteMessage;
  String get deleteConfirm;
  String get deleted;

  String consentTitle(bool recording);
  String get formTitle;
  String get explanationTitle;
  String includeEarlier(String count);
  String get includeEarlierHelp;
  String get agree;
  String get decline;
  String get turnedOn;
  String get checkOff;
  String recordingOff(String? count);
  String get textChanged;
  String get notOfferedNow;

  String unbindRecordings(String count);
  String get accountRecordings;
}

class _Zh extends WakeStrings {
  const _Zh();

  @override
  String get title => '唤醒词';
  @override
  String get wakeWord => '唤醒词';
  @override
  String get builtIn => '玩具固件自带的唤醒词';
  @override
  String get sensitivity => '灵敏度';
  @override
  String get low => '低';
  @override
  String get medium => '中';
  @override
  String get high => '高';
  @override
  String get lowHelp => '要说得更清楚、离得更近才会醒，也更少被别的声音吵醒。';
  @override
  String get mediumHelp => '叫醒的难易和被误唤醒的多少，两者折中。';
  @override
  String get highHelp => '小声或离得远也更容易叫醒，没在叫它时也更容易醒。';
  @override
  String withDefault(String level) => '$level（默认）';
  @override
  String get useDefault => '恢复默认';
  @override
  String get notAppliedTitle => '固件更新后生效';
  @override
  String get notApplied => '这台玩具现在的固件还不支持调整灵敏度。你的选择会保存下来，固件更新后生效。';
  @override
  String get ownerNote => '只有主人可以修改这些设置。';
  @override
  String get saved => '已保存';

  @override
  String get checkTitle => '云端校验唤醒';
  @override
  String checkPurpose(String? provider) =>
      '用来判断玩具醒来时是不是真的有人叫了唤醒词。打开后，唤醒时的几秒声音会发给'
      '${provider == null ? '语音识别服务商' : '语音识别服务商“$provider”'}。';
  @override
  String get checkNotKept => '本平台不保存这段声音，只统计校验结果。';
  @override
  String get checkAgainNote => '说明更新或更换服务商后，需要你重新同意。';
  @override
  String get checkTextLapsed => '同意说明更新了，之前的同意不再有效，现在不会发送声音。';
  @override
  String get checkProviderLapsed => '语音服务商换了，之前的同意不再有效，现在不会发送声音。';
  @override
  String get agreeAgain => '需要的话请重新同意。';
  @override
  String get withdraw => '撤回之前的同意';
  @override
  String get providerChanged => '语音服务商刚刚换了，请看过后再决定';
  @override
  String get checkNotInUse => '现在没有在使用这项功能。关闭可以撤回你的同意。';

  @override
  String get recordingTitle => '保存唤醒录音用于训练';
  @override
  String get recordingWhat => '打开后，玩具被唤醒时那几秒带唤醒词的声音会保存下来，用来训练和改进唤醒词识别。';
  @override
  String recordingKept(int days, String formatted) =>
      '每条录音保存 $formatted 天，到期删除。';
  @override
  String get recordingRevoke => '可以随时关闭。关闭、解绑或注销账号后，平台保存的这些录音会删除。';
  @override
  String recordingCount(String count) => '目前保存了 $count 条录音';
  @override
  String recordingEarlier(String count) =>
      '其中 $count 条是按以前的说明录的，现在不会使用，到期或关闭时删除。';
  @override
  String get recordingLapsed => '说明更新了，之前的同意不再有效，现在不再录音。需要的话请重新同意。';
  @override
  String get recordingClosed => '现在不再收集新的录音。';
  @override
  String get deleteRecordings => '删除已保存的录音';
  @override
  String get deleteTitle => '删除录音';
  @override
  String get deleteMessage => '平台保存的这台玩具的唤醒录音会全部删除，无法恢复。';
  @override
  String get deleteConfirm => '删除';
  @override
  String get deleted => '录音已删除';

  @override
  String consentTitle(bool recording) => recording ? '同意保存录音' : '同意云端校验';
  @override
  String get formTitle => '同意书';
  @override
  String get explanationTitle => '这项授权是什么';
  @override
  String includeEarlier(String count) => '以前保存的 $count 条录音也按这份说明使用';
  @override
  String get includeEarlierHelp => '不勾选也可以开启，以前的录音不会被使用。';
  @override
  String get agree => '同意并开启';
  @override
  String get decline => '不同意';
  @override
  String get turnedOn => '已开启';
  @override
  String get checkOff => '已关闭，唤醒时的声音不再发给服务商';
  @override
  String recordingOff(String? count) =>
      count == null ? '已关闭，没有保存的录音' : '已关闭，删除了 $count 条录音';
  @override
  String get textChanged => '说明刚刚更新了，请看过新的内容再决定';
  @override
  String get notOfferedNow => '现在不能开启这项授权';

  @override
  String unbindRecordings(String count) => '这台玩具保存的 $count 条唤醒录音会一起删除。';
  @override
  String get accountRecordings => '保存的唤醒录音会一起删除';
}

class _En extends WakeStrings {
  const _En();

  @override
  String get title => 'Wake word';
  @override
  String get wakeWord => 'Wake word';
  @override
  String get builtIn => 'The one built into the toy’s firmware';
  @override
  String get sensitivity => 'Sensitivity';
  @override
  String get low => 'Low';
  @override
  String get medium => 'Medium';
  @override
  String get high => 'High';
  @override
  String get lowHelp =>
      'The word has to be said more clearly and closer; other sounds wake '
      'the toy less.';
  @override
  String get mediumHelp =>
      'A balance between waking it easily and waking it by mistake.';
  @override
  String get highHelp =>
      'Wakes more easily from further away or said quietly, and also when '
      'nobody called it.';
  @override
  String withDefault(String level) => '$level (default)';
  @override
  String get useDefault => 'Use the default';
  @override
  String get notAppliedTitle => 'Takes effect after an update';
  @override
  String get notApplied =>
      'This toy’s firmware cannot change its sensitivity yet. Your choice is '
      'saved and takes effect after a firmware update.';
  @override
  String get ownerNote => 'Only the owner can change these settings.';
  @override
  String get saved => 'Saved';

  @override
  String get checkTitle => 'Check wake-ups in the cloud';
  @override
  String checkPurpose(String? provider) =>
      'Tells whether someone really said the wake word when the toy woke. '
      'While on, the few seconds of sound at a wake-up are sent to '
      '${provider == null ? 'a speech provider' : 'the speech provider “$provider”'}.';
  @override
  String get checkNotKept =>
      'This platform does not keep that sound; it only counts the results.';
  @override
  String get checkAgainNote =>
      'A new text or another provider needs your agreement again.';
  @override
  String get checkTextLapsed =>
      'The consent text has changed, so the earlier consent no longer counts '
      'and no sound is sent.';
  @override
  String get checkProviderLapsed =>
      'The speech provider has changed, so the earlier consent no longer '
      'counts and no sound is sent.';
  @override
  String get agreeAgain => 'Agree again if you want this.';
  @override
  String get withdraw => 'Withdraw the earlier consent';
  @override
  String get providerChanged =>
      'The speech provider has just changed. Look again before deciding';
  @override
  String get checkNotInUse =>
      'This is not in use at the moment. Turn it off to withdraw your consent.';

  @override
  String get recordingTitle => 'Keep wake-up recordings for training';
  @override
  String get recordingWhat =>
      'While on, the few seconds with the wake word when the toy wakes are '
      'kept, to train and improve wake word recognition.';
  @override
  String recordingKept(int days, String formatted) =>
      'Each recording is kept for $formatted ${days == 1 ? 'day' : 'days'}, '
      'then deleted.';
  @override
  String get recordingRevoke =>
      'You can turn this off at any time. Turning it off, removing the toy or '
      'deleting your account deletes the recordings this platform keeps.';
  @override
  String recordingCount(String count) => 'Recordings kept now: $count';
  @override
  String recordingEarlier(String count) =>
      'Made under an earlier text: $count. They are not used, and are deleted '
      'when they expire or when you turn this off.';
  @override
  String get recordingLapsed =>
      'The text has changed, so the earlier consent no longer counts and '
      'nothing is recorded. Agree again if you want this.';
  @override
  String get recordingClosed => 'No new recordings are collected any more.';
  @override
  String get deleteRecordings => 'Delete the recordings';
  @override
  String get deleteTitle => 'Delete recordings';
  @override
  String get deleteMessage =>
      'All wake-up recordings of this toy kept by the platform are deleted. '
      'This cannot be undone.';
  @override
  String get deleteConfirm => 'Delete';
  @override
  String get deleted => 'Recordings deleted';

  @override
  String consentTitle(bool recording) =>
      recording ? 'Agree to recordings' : 'Agree to the cloud check';
  @override
  String get formTitle => 'Consent form';
  @override
  String get explanationTitle => 'What you are agreeing to';
  @override
  String includeEarlier(String count) =>
      'Also use the recordings kept from before under this text: $count';
  @override
  String get includeEarlierHelp =>
      'You can turn this on without ticking it; the earlier ones then stay '
      'unused.';
  @override
  String get agree => 'Agree and turn on';
  @override
  String get decline => 'Do not agree';
  @override
  String get turnedOn => 'Turned on';
  @override
  String get checkOff =>
      'Turned off. Wake-up sound is no longer sent to the provider';
  @override
  String recordingOff(String? count) => count == null
      ? 'Turned off. There were no recordings'
      : 'Turned off. Recordings deleted: $count';
  @override
  String get textChanged =>
      'The text has just changed. Read the new one before deciding';
  @override
  String get notOfferedNow => 'This cannot be turned on at the moment';

  @override
  String unbindRecordings(String count) =>
      'Wake-up recordings kept for this toy are deleted with it: $count.';
  @override
  String get accountRecordings => 'Kept wake-up recordings are deleted too';
}
