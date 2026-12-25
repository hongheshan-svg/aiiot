import 'package:flutter/widgets.dart';
import 'package:intl/intl.dart';

import 'strings.dart';

/// Texts used by more than one feature.
abstract class CoreStrings {
  const CoreStrings();

  static const all = Strings<CoreStrings>({
    'zh': _CoreStringsZh(),
    'en': _CoreStringsEn(),
  });

  static CoreStrings of(BuildContext context) => all.of(context);

  String get tabHome;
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

  String get back;
  String get more;
  String get show;
  String get hide;
  String get loading;
  String get loadMore;
  String get refreshFailed;

  /// For a save that timed out: it may or may not have happened.
  String get resultUncertain;
  String step(int current, int total);
  String get language;

  String get terms;
  String get and;
  String get privacy;
  String get agreed;

  String get justNow;
  String minutesAgo(int count);
  String hoursAgo(int count);
  String daysAgo(int count);
}

class _CoreStringsZh extends CoreStrings {
  const _CoreStringsZh();

  static String _number(int value) =>
      NumberFormat.decimalPattern('zh').format(value);

  @override
  String get back => '返回';
  @override
  String get more => '更多';
  @override
  String get show => '显示';
  @override
  String get hide => '隐藏';
  @override
  String get loading => '加载中';
  @override
  String get loadMore => '查看更多';
  @override
  String get refreshFailed => '刷新失败，当前是上次的内容。点此重试';
  @override
  String get resultUncertain => '未收到保存结果，请刷新资料确认，勿重复提交';
  @override
  String step(int current, int total) =>
      '第 ${_number(current)} 步，共 ${_number(total)} 步';
  @override
  String get language => '语言';
  @override
  String get terms => '服务协议';
  @override
  String get and => '与';
  @override
  String get privacy => '隐私政策';
  @override
  String get agreed => '已阅读并同意';
  @override
  String get tabHome => '首页';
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
  String get loadFailed => '读取失败，请重试';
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
  String minutesAgo(int count) => '${_number(count)} 分钟前';
  @override
  String hoursAgo(int count) => '${_number(count)} 小时前';
  @override
  String daysAgo(int count) => '${_number(count)} 天前';
}

class _CoreStringsEn extends CoreStrings {
  const _CoreStringsEn();

  static String _number(int value) =>
      NumberFormat.decimalPattern('en').format(value);

  @override
  String get back => 'Back';
  @override
  String get more => 'More';
  @override
  String get show => 'Show';
  @override
  String get hide => 'Hide';
  @override
  String get loading => 'Loading';
  @override
  String get loadMore => 'Show more';
  @override
  String get refreshFailed =>
      "Couldn't refresh; this is what was here before. Tap to try again.";
  @override
  String get resultUncertain =>
      'No answer yet. Reload to check before trying again.';
  @override
  String step(int current, int total) =>
      'Step ${_number(current)} of ${_number(total)}';
  @override
  String get language => 'Language';
  @override
  String get terms => 'Terms of Service';
  @override
  String get and => 'and';
  @override
  String get privacy => 'Privacy Policy';
  @override
  String get agreed => 'I have read and agree to the';
  @override
  String get tabHome => 'Home';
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
  String get loadFailed => "Couldn't load this. Try again.";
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
  String minutesAgo(int count) => '${_number(count)} min ago';
  @override
  String hoursAgo(int count) =>
      count == 1 ? '1 hour ago' : '${_number(count)} hours ago';
  @override
  String daysAgo(int count) =>
      count == 1 ? 'yesterday' : '${_number(count)} days ago';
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
