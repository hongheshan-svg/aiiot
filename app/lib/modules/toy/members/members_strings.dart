import 'package:flutter/widgets.dart';
import 'package:intl/intl.dart';

import '../../../core/i18n/strings.dart';

abstract class MembersStrings {
  const MembersStrings();

  static const all = Strings<MembersStrings>({
    'zh': _MembersStringsZh(),
    'en': _MembersStringsEn(),
  });

  static MembersStrings of(BuildContext context) => all.of(context);

  // List
  String get title;
  String get intro;
  String get notPassword;
  String get off;
  String get adult;
  String get child;
  String get enrolled;
  String get notEnrolled;
  String get needsEnrolment;
  String get add;
  String get empty;
  String get limitReached;

  // Form
  String get editTitle;
  String get name;
  String get nameHint;
  String get nameHelp;
  String get saved;
  String get roleChangeTitle;
  String get roleChangeMessage;

  // Detail
  String get edit;
  String get voice;
  String get enrol;
  String get enrolAgain;
  String consentedAt(String date);
  String get deleteVoiceprint;
  String deleteVoiceprintMessage(String name);
  String get voiceprintDeleted;
  String get deleteMember;
  String deleteMemberTitle(String name);
  String get deleteMemberMessage;
  String get lastVoiceprint;
  String get deleted;

  // Enrolment
  String get enrolTitle;
  String consentFor(String name);
  String get whatTitle;
  String what(String name);
  String get purposeTitle;
  String get purpose;
  String get afterTitle;
  String after(String name);
  String get mistakesTitle;
  String get mistakes;
  String get removalTitle;
  String get removal;
  String get consentChild;
  String consentAdult(String name);
  String get agreeContinue;
  String readPrompt(String name);
  String sentenceOf(int index, int total);

  /// What is read aloud, easy for a child to repeat.
  List<String> get sentences;
  String quiet(String name);
  String get microphone;
  String get redo;
  String get exitTitle;
  String get exitMessage;
  String get exit;
  String get processing;
  String get done;
  String get failed;
  String get unavailable;
}

class _MembersStringsZh extends MembersStrings {
  const _MembersStringsZh();

  static String _number(int value) =>
      NumberFormat.decimalPattern('zh').format(value);

  @override
  String get title => '家庭成员';
  @override
  String get intro =>
      '录入声音后，玩具能认出是谁在说话：叫得出名字、分别记住聊过的事，并区分大人和孩子。只有大人的声音能让玩具改设置。';
  @override
  String get notPassword => '认人可能出错，不能当密码用。';
  @override
  String get off => '认人功能目前没有开放。已有的资料和声纹仍可查看和删除。';
  @override
  String get adult => '大人';
  @override
  String get child => '孩子';
  @override
  String get enrolled => '已录入';
  @override
  String get notEnrolled => '未录入';
  @override
  String get needsEnrolment => '需要重录';
  @override
  String get add => '添加家庭成员';
  @override
  String get empty => '还没有家庭成员';
  @override
  String get limitReached => '成员数量已达上限';
  @override
  String get editTitle => '修改资料';
  @override
  String get name => '称呼';
  @override
  String get nameHint => '例如：小名';
  @override
  String get nameHelp => '玩具会用这个称呼。';
  @override
  String get saved => '保存成功';
  @override
  String get roleChangeTitle => '修改身份？';
  @override
  String get roleChangeMessage => '改了之后要重新同意、重新录入声音。';
  @override
  String get edit => '修改';
  @override
  String get voice => '声音';
  @override
  String get enrol => '录入声音';
  @override
  String get enrolAgain => '重新录入声音';
  @override
  String consentedAt(String date) => '$date 同意并录入';
  @override
  String get deleteVoiceprint => '删除声纹';
  @override
  String deleteVoiceprintMessage(String name) => '删除后玩具不再认出$name。';
  @override
  String get voiceprintDeleted => '声音已删除';
  @override
  String get deleteMember => '删除这个家庭成员';
  @override
  String deleteMemberTitle(String name) => '删除“$name”？';
  @override
  String get deleteMemberMessage => '称呼和声纹会一起删除，不能恢复。';
  @override
  String get lastVoiceprint => '开着“只回应登记过的人”的玩具会改为关闭。';
  @override
  String get deleted => '已删除';
  @override
  String get enrolTitle => '录入声音';
  @override
  String consentFor(String name) => '这份同意只针对：$name';
  @override
  String get whatTitle => '处理什么';
  @override
  String what(String name) => '$name读的几句话会算成一组声音特征（声纹）。声纹是生物识别信息。';
  @override
  String get purposeTitle => '用来做什么';
  @override
  String get purpose => '认出是谁在说话、区分大人和孩子、按你的设置只回应登记过的人。';
  @override
  String get afterTitle => '登记之后';
  @override
  String after(String name) => '玩具听到并且有把握认出是$name的话，会用来让声纹保持准确。';
  @override
  String get mistakesTitle => '可能认错';
  @override
  String get mistakes => '声音相近、感冒、环境吵都会影响，孩子的声音更难认准。它不能当密码。';
  @override
  String get removalTitle => '怎么删除';
  @override
  String get removal => '随时可以删除声纹；删除成员或注销账号时一起删除。';
  @override
  String get consentChild => '我是这个孩子的监护人，同意采集并使用孩子的声纹';
  @override
  String consentAdult(String name) => '我就是$name本人（或$name已当面同意），同意采集并使用声纹';
  @override
  String get agreeContinue => '同意并继续';
  @override
  String readPrompt(String name) => '请$name读下面这句话';
  @override
  String sentenceOf(int index, int total) =>
      '第 ${_number(index)} / ${_number(total)} 句';
  @override
  List<String> get sentences => const [
    '小兔子蹦蹦跳跳，去树林里找胡萝卜。',
    '天上的星星亮晶晶，月亮弯弯像小船。',
    '我喜欢听故事，也喜欢和大家一起玩游戏。',
  ];
  @override
  String quiet(String name) =>
      '找个安静的房间，按平时说话的距离录。只让$name本人说话，旁边的人先别出声。'
      '孩子不认字时，大人先念一遍，念完再点开始，让孩子跟着说。';
  @override
  String get microphone => '需要用到麦克风：只在朗读时录音，录音不保存在手机上，离开页面就停止。';
  @override
  String get redo => '重新录这一句';
  @override
  String get exitTitle => '要退出吗？';
  @override
  String get exitMessage => '录好的句子会丢弃。';
  @override
  String get exit => '退出';
  @override
  String get processing => '正在处理…';
  @override
  String get done => '录入完成';
  @override
  String get failed => '这次没有成功';
  @override
  String get unavailable => '认人功能现在用不了，请稍后再试';
}

class _MembersStringsEn extends MembersStrings {
  const _MembersStringsEn();

  static String _number(int value) =>
      NumberFormat.decimalPattern('en').format(value);

  @override
  String get title => 'Family members';
  @override
  String get intro =>
      'Once a voice is enrolled, the toy can tell who is speaking: it uses their '
      'name, remembers each person’s conversations and tells grown-ups from '
      'children. Only a grown-up’s voice can make the toy change settings.';
  @override
  String get notPassword =>
      "Recognition can be wrong. It isn't a password of any kind.";
  @override
  String get off =>
      "Voice recognition isn't available right now. You can still view and delete "
      "what's saved.";
  @override
  String get adult => 'Grown-up';
  @override
  String get child => 'Child';
  @override
  String get enrolled => 'Enrolled';
  @override
  String get notEnrolled => 'Not enrolled';
  @override
  String get needsEnrolment => 'Enrol again';
  @override
  String get add => 'Add a family member';
  @override
  String get empty => 'No family members yet';
  @override
  String get limitReached => "You've reached the maximum number of members";
  @override
  String get editTitle => 'Edit details';
  @override
  String get name => 'Name';
  @override
  String get nameHint => 'For example, a nickname';
  @override
  String get nameHelp => 'This is what the toy will call them.';
  @override
  String get saved => 'Saved';
  @override
  String get roleChangeTitle => 'Change this?';
  @override
  String get roleChangeMessage =>
      "You'll need to consent and enrol their voice again.";
  @override
  String get edit => 'Edit';
  @override
  String get voice => 'Voice';
  @override
  String get enrol => 'Enrol their voice';
  @override
  String get enrolAgain => 'Enrol their voice again';
  @override
  String consentedAt(String date) => 'Consented and enrolled on $date';
  @override
  String get deleteVoiceprint => 'Delete voiceprint';
  @override
  String deleteVoiceprintMessage(String name) =>
      'The toy will no longer recognise $name.';
  @override
  String get voiceprintDeleted => 'Voiceprint deleted';
  @override
  String get deleteMember => 'Delete this family member';
  @override
  String deleteMemberTitle(String name) => 'Delete “$name”?';
  @override
  String get deleteMemberMessage =>
      "Their name and voiceprint will be deleted. This can't be undone.";
  @override
  String get lastVoiceprint =>
      'Toys set to answer only enrolled people will stop doing so.';
  @override
  String get deleted => 'Deleted';
  @override
  String get enrolTitle => 'Enrol a voice';
  @override
  String consentFor(String name) => 'This consent is for $name only';
  @override
  String get whatTitle => 'What is processed';
  @override
  String what(String name) =>
      'The sentences $name reads are turned into a set of voice features (a '
      'voiceprint). A voiceprint is biometric data.';
  @override
  String get purposeTitle => 'What it is for';
  @override
  String get purpose =>
      'To tell who is speaking, to tell grown-ups from children, and to answer '
      'only enrolled people if you choose so.';
  @override
  String get afterTitle => 'After enrolment';
  @override
  String after(String name) =>
      'When the toy hears $name and is confident about it, it uses what it heard '
      'to keep the voiceprint accurate.';
  @override
  String get mistakesTitle => 'It can be wrong';
  @override
  String get mistakes =>
      'Similar voices, a cold or noise all affect it, and children are harder to '
      "recognise. It can't be used as a password.";
  @override
  String get removalTitle => 'How to delete it';
  @override
  String get removal =>
      'You can delete the voiceprint at any time. Deleting the member or your '
      'account deletes it too.';
  @override
  String get consentChild =>
      "I am this child's guardian and I agree to the child's voiceprint being "
      'collected and used';
  @override
  String consentAdult(String name) =>
      'I am $name (or $name has agreed in person), and I agree to the voiceprint '
      'being collected and used';
  @override
  String get agreeContinue => 'Agree and continue';
  @override
  String readPrompt(String name) => '$name, please read this sentence';
  @override
  String sentenceOf(int index, int total) =>
      'Sentence ${_number(index)} of ${_number(total)}';
  @override
  List<String> get sentences => const [
    'The little rabbit hops into the woods to look for carrots.',
    'The stars are shining and the moon looks like a little boat.',
    'I love stories, and I love playing games with everyone.',
  ];
  @override
  String quiet(String name) =>
      'Find a quiet room and speak from your usual distance. Only $name should '
      "speak. If a child can't read yet, say the sentence first, then tap start "
      'and let them repeat it.';
  @override
  String get microphone =>
      'The microphone is used only while reading. Recordings are not kept on your '
      'phone, and recording stops when you leave the page.';
  @override
  String get redo => 'Record this sentence again';
  @override
  String get exitTitle => 'Leave?';
  @override
  String get exitMessage => 'The sentences already recorded will be discarded.';
  @override
  String get exit => 'Leave';
  @override
  String get processing => 'Processing…';
  @override
  String get done => 'Voice enrolled';
  @override
  String get failed => "That didn't work";
  @override
  String get unavailable =>
      "Voice recognition isn't available right now. Try again later.";
}
