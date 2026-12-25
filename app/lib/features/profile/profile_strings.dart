import 'package:flutter/widgets.dart';

import '../../core/i18n/strings.dart';

abstract class ProfileStrings {
  const ProfileStrings();

  static const all = Strings<ProfileStrings>({
    'zh': _ProfileStringsZh(),
    'en': _ProfileStringsEn(),
  });

  static ProfileStrings of(BuildContext context) => all.of(context);

  String get title;
  String get message;
  String get edit;
  String get editMessage;
  String get settings;
  String get settingsMessage;
  String get legal;
  String get legalMessage;
  String get deleteAccount;
  String get deleteAccountMessage;
  String get signOut;
}

class _ProfileStringsZh extends ProfileStrings {
  const _ProfileStringsZh();

  @override
  String get title => '我的';
  @override
  String get message => '这里会显示头像、昵称和常用设置。';
  @override
  String get edit => '编辑资料';
  @override
  String get editMessage => '这里可以修改昵称和头像。';
  @override
  String get settings => '设置';
  @override
  String get settingsMessage => '这里可以切换语言和深色模式，也会显示版本号。';
  @override
  String get legal => '协议与支持';
  @override
  String get legalMessage => '这里会列出用户协议、隐私政策和客服入口。';
  @override
  String get deleteAccount => '注销账号';
  @override
  String get deleteAccountMessage => '这里会说明注销的后果，确认后删除账号。';
  @override
  String get signOut => '退出登录';
}

class _ProfileStringsEn extends ProfileStrings {
  const _ProfileStringsEn();

  @override
  String get title => 'Me';
  @override
  String get message => 'Your picture, name and settings will be here.';
  @override
  String get edit => 'Edit profile';
  @override
  String get editMessage => 'Change your name and picture here.';
  @override
  String get settings => 'Settings';
  @override
  String get settingsMessage =>
      'Language, dark mode and the app version will be here.';
  @override
  String get legal => 'Legal and support';
  @override
  String get legalMessage =>
      'The terms, the privacy policy and support will be linked here.';
  @override
  String get deleteAccount => 'Delete account';
  @override
  String get deleteAccountMessage =>
      'What deleting means will be explained here before you confirm.';
  @override
  String get signOut => 'Sign out';
}
