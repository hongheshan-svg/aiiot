import 'package:flutter/widgets.dart';
import 'package:intl/intl.dart';

import '../../core/i18n/strings.dart';

abstract class ProfileStrings {
  const ProfileStrings();

  static const all = Strings<ProfileStrings>({
    'zh': _ProfileStringsZh(),
    'en': _ProfileStringsEn(),
  });

  static ProfileStrings of(BuildContext context) => all.of(context);

  String get title;
  String get accountInfo;
  String get myVoices;
  String get familyMembers;

  /// [count] is formatted already.
  String voiceCount(String count);
  String memberCount(String count);

  /// Added to what deleting the account removes.
  String get voiceDataConsequence;
  String get settings;
  String get settingsValue;
  String get about;
  String get help;
  String get profileStale;
  String get nickname;
  String get nicknameHint;
  String get phone;
  String get email;
  String get created;
  String get saved;
  String get discardTitle;
  String get discardMessage;
  String get discard;
  String get signOut;
  String get signOutTitle;
  String get deleteAccount;
  String get noticeTitle;
  String get confirmAccountLabel;
  String get mismatch;
  String get understood;
  String get confirmDelete;
  String get finalTitle;
  String get finalMessage;
  String get finalAction;
  String get deleted;
  String get uncertain;
  String get check;
  String get stillThere;
  String get language;
  String get followSystem;
  String get terms;
  String get privacy;
  String get licenses;
  String devices(int count);
  String version(String version);
  String confirmAccount(String account);
  List<String> get consequences;
}

class _ProfileStringsZh extends ProfileStrings {
  const _ProfileStringsZh();

  static String _number(int value) =>
      NumberFormat.decimalPattern('zh').format(value);
  @override
  String devices(int count) => '${_number(count)} 台设备';
  @override
  String version(String version) => '版本 $version';
  @override
  String confirmAccount(String account) => '请输入当前登录账号以确认：$account';
  @override
  List<String> get consequences => const [
    '账号注销后无法恢复。',
    '名下的玩具全部解绑；由你管理的玩具会恢复为未激活状态。',
    '你创建的角色和玩具的对话记录会被删除。',
    '手机号或邮箱以后可以重新注册，但不会找回任何内容。',
  ];
  @override
  String get title => '我的';
  @override
  String get accountInfo => '账号信息';
  @override
  String get settings => '通用设置';
  @override
  String get settingsValue => '语言';
  @override
  String get about => '关于';
  @override
  String get help => '帮助与支持';
  @override
  String get profileStale => '账号资料没有刷新成功。点此重试';
  @override
  String get nickname => '用户昵称';
  @override
  String get nicknameHint => '请输入用户昵称';
  @override
  String get phone => '已绑定手机号';
  @override
  String get email => '邮箱';
  @override
  String get created => '创建时间';
  @override
  String get saved => '保存成功';
  @override
  String get discardTitle => '放弃修改？';
  @override
  String get discardMessage => '刚才的修改还没有保存。';
  @override
  String get discard => '放弃';
  @override
  String get signOut => '退出账号';
  @override
  String get signOutTitle => '确认退出账号？';
  @override
  String get deleteAccount => '注销账号';
  @override
  String get noticeTitle => '注销须知';
  @override
  String get confirmAccountLabel => '当前登录账号';
  @override
  String get mismatch => '输入的账号和你现在登录的账号不一致';
  @override
  String get understood => '我已阅读并理解上述注销结果';
  @override
  String get confirmDelete => '确认注销账号';
  @override
  String get finalTitle => '确认注销账号？';
  @override
  String get finalMessage => '确认后立即注销：没有冷静期，不能撤销，账号无法恢复。';
  @override
  String get finalAction => '确认注销';
  @override
  String get deleted => '账号已注销';
  @override
  String get uncertain => '尚未确认注销结果，请重新检查账号状态；不要重复提交。';
  @override
  String get check => '重新检查账号状态';
  @override
  String get stillThere => '账号还在，没有注销';
  @override
  String get language => '语言';
  @override
  String get followSystem => '跟随系统';
  @override
  String get terms => '服务协议';
  @override
  String get privacy => '隐私政策';
  @override
  String get licenses => '开源许可';
  @override
  String get myVoices => '我的声音';
  @override
  String get familyMembers => '家庭成员';
  @override
  String voiceCount(String count) => '$count 个';
  @override
  String memberCount(String count) => '$count 人';
  @override
  String get voiceDataConsequence => '你录制的声音、家庭成员资料和声纹会一起删除';
}

class _ProfileStringsEn extends ProfileStrings {
  const _ProfileStringsEn();

  static String _number(int value) =>
      NumberFormat.decimalPattern('en').format(value);
  @override
  String devices(int count) =>
      count == 1 ? '1 device' : '${_number(count)} devices';
  @override
  String version(String version) => 'Version $version';
  @override
  String confirmAccount(String account) =>
      'To confirm, enter the account you are signed in with: $account';
  @override
  List<String> get consequences => const [
    'A deleted account cannot be recovered.',
    'All your toys are unbound. Toys you own are reset to not set up.',
    'Characters you created and conversation history are deleted.',
    'You can register the phone number or email again, but nothing comes back.',
  ];
  @override
  String get title => 'Me';
  @override
  String get accountInfo => 'Account';
  @override
  String get settings => 'Settings';
  @override
  String get settingsValue => 'Language';
  @override
  String get about => 'About';
  @override
  String get help => 'Help and support';
  @override
  String get profileStale => "Couldn't update your details. Tap to try again.";
  @override
  String get nickname => 'Name';
  @override
  String get nicknameHint => 'Enter your name';
  @override
  String get phone => 'Phone';
  @override
  String get email => 'Email';
  @override
  String get created => 'Created';
  @override
  String get saved => 'Saved';
  @override
  String get discardTitle => 'Discard changes?';
  @override
  String get discardMessage => 'Your changes have not been saved.';
  @override
  String get discard => 'Discard';
  @override
  String get signOut => 'Sign out';
  @override
  String get signOutTitle => 'Sign out?';
  @override
  String get deleteAccount => 'Delete account';
  @override
  String get noticeTitle => 'Before you delete';
  @override
  String get confirmAccountLabel => 'Current account';
  @override
  String get mismatch =>
      "This doesn't match the account you are signed in with";
  @override
  String get understood => 'I have read and understand what will happen';
  @override
  String get confirmDelete => 'Delete my account';
  @override
  String get finalTitle => 'Delete your account?';
  @override
  String get finalMessage =>
      'This happens at once. There is no waiting period, it cannot be undone, and the account cannot be recovered.';
  @override
  String get finalAction => 'Delete';
  @override
  String get deleted => 'Account deleted';
  @override
  String get uncertain =>
      "We couldn't confirm the deletion. Check the account before doing anything else; don't submit again.";
  @override
  String get check => 'Check account';
  @override
  String get stillThere => 'The account still exists';
  @override
  String get language => 'Language';
  @override
  String get followSystem => 'System default';
  @override
  String get terms => 'Terms of Service';
  @override
  String get privacy => 'Privacy Policy';
  @override
  String get licenses => 'Open source licenses';
  @override
  String get myVoices => 'My voices';
  @override
  String get familyMembers => 'Family members';
  @override
  String voiceCount(String count) => count;
  @override
  String memberCount(String count) => count;
  @override
  String get voiceDataConsequence =>
      'The voices you recorded, your family members and their voiceprints are '
      'deleted too';
}
