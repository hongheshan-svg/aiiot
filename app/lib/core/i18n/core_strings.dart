import 'package:flutter/widgets.dart';

import 'strings.dart';

/// Texts used by more than one feature.
abstract class CoreStrings {
  const CoreStrings();

  static const all = Strings<CoreStrings>(
    zh: _CoreStringsZh(),
    en: _CoreStringsEn(),
  );

  static CoreStrings of(BuildContext context) => all.of(context);

  String get tabDevices;
  String get tabAgents;
  String get tabProfile;

  String get retry;
  String get cancel;
  String get confirm;
  String get save;
  String get delete;
  String get done;
  String get loadFailed;
  String get pageNotFound;
  String get backHome;
  String get developmentPreview;
  String get comingSoon;

  String get justNow;
  String minutesAgo(int count);
  String hoursAgo(int count);
  String daysAgo(int count);
}

class _CoreStringsZh extends CoreStrings {
  const _CoreStringsZh();

  @override
  String get tabDevices => '设备';
  @override
  String get tabAgents => '角色';
  @override
  String get tabProfile => '我的';
  @override
  String get retry => '重试';
  @override
  String get cancel => '取消';
  @override
  String get confirm => '确定';
  @override
  String get save => '保存';
  @override
  String get delete => '删除';
  @override
  String get done => '完成';
  @override
  String get loadFailed => '没能加载出来';
  @override
  String get pageNotFound => '找不到这个页面';
  @override
  String get backHome => '回到首页';
  @override
  String get developmentPreview => '开发预览';
  @override
  String get comingSoon => '这个页面还在制作中';
  @override
  String get justNow => '刚刚';
  @override
  String minutesAgo(int count) => '$count 分钟前';
  @override
  String hoursAgo(int count) => '$count 小时前';
  @override
  String daysAgo(int count) => '$count 天前';
}

class _CoreStringsEn extends CoreStrings {
  const _CoreStringsEn();

  @override
  String get tabDevices => 'Devices';
  @override
  String get tabAgents => 'Characters';
  @override
  String get tabProfile => 'Me';
  @override
  String get retry => 'Try again';
  @override
  String get cancel => 'Cancel';
  @override
  String get confirm => 'OK';
  @override
  String get save => 'Save';
  @override
  String get delete => 'Delete';
  @override
  String get done => 'Done';
  @override
  String get loadFailed => "Couldn't load this";
  @override
  String get pageNotFound => 'Page not found';
  @override
  String get backHome => 'Go home';
  @override
  String get developmentPreview => 'Development preview';
  @override
  String get comingSoon => 'This page is still being built';
  @override
  String get justNow => 'just now';
  @override
  String minutesAgo(int count) => '$count min ago';
  @override
  String hoursAgo(int count) => count == 1 ? '1 hour ago' : '$count hours ago';
  @override
  String daysAgo(int count) => count == 1 ? 'yesterday' : '$count days ago';
}

/// "5 小时前" / "5 hours ago".
String relativeTime(BuildContext context, DateTime time, {DateTime? now}) {
  final strings = CoreStrings.of(context);
  final elapsed = (now ?? DateTime.now()).difference(time);
  if (elapsed.inMinutes < 1) return strings.justNow;
  if (elapsed.inHours < 1) return strings.minutesAgo(elapsed.inMinutes);
  if (elapsed.inDays < 1) return strings.hoursAgo(elapsed.inHours);
  return strings.daysAgo(elapsed.inDays);
}
