import 'package:flutter/widgets.dart';

import '../../core/i18n/strings.dart';

/// Alarms, worded from the codes and values the server sends.
abstract class AlarmsStrings {
  const AlarmsStrings();

  static const all = Strings<AlarmsStrings>({
    'zh': _AlarmsStringsZh(),
    'en': _AlarmsStringsEn(),
  });

  static AlarmsStrings of(BuildContext context) => all.of(context);

  String get title;
  String get active;
  String get past;
  String get noActive;
  String get noPast;

  /// An alarm raised before the user had access is not listed, even while its
  /// condition lasts.
  String get sinceAccess;
  String severity(String code);

  /// [value] and [threshold] come with their unit; [comparison] is the rule's,
  /// null once the rule is gone.
  String message(
    String property,
    String value,
    String? comparison,
    String? threshold,
  );
  String since(String when);
  String cleared(String from, String to);
  String get acknowledge;
  String acknowledgedByUser(String when);
  String acknowledgedByStaff(String when);
  String get acknowledged;

  /// Said by a screen reader of the alarm a notification led to.
  String get fromNotification;
  String get gone;
  String get deviceGone;
}

class _AlarmsStringsZh extends AlarmsStrings {
  const _AlarmsStringsZh();

  @override
  String get title => '告警';
  @override
  String get active => '进行中';
  @override
  String get past => '历史';
  @override
  String get noActive => '没有进行中的告警';
  @override
  String get noPast => '没有历史告警';
  @override
  String get sinceAccess => '只列出你能访问设备之后发生的告警';
  @override
  String severity(String code) => switch (code) {
    'critical' => '严重',
    'info' => '提示',
    _ => '警告',
  };
  @override
  String message(
    String property,
    String value,
    String? comparison,
    String? threshold,
  ) => switch ((comparison, threshold)) {
    ('>', final limit?) => '$property $value，高于上限 $limit',
    ('>=', final limit?) => '$property $value，达到上限 $limit',
    ('<', final limit?) => '$property $value，低于下限 $limit',
    ('<=', final limit?) => '$property $value，达到下限 $limit',
    _ => '$property异常，读数 $value',
  };
  @override
  String since(String when) => '$when开始';
  @override
  String cleared(String from, String to) => '$from 至 $to，已解除';
  @override
  String get acknowledge => '确认告警';
  @override
  String acknowledgedByUser(String when) => '已由 App 用户确认 · $when';
  @override
  String acknowledgedByStaff(String when) => '已由厂家人员确认 · $when';
  @override
  String get acknowledged => '已确认';
  @override
  String get fromNotification => '通知指向的告警';
  @override
  String get gone => '这条告警已经不在了';
  @override
  String get deviceGone => '这台设备已经不在你的账号里';
}

class _AlarmsStringsEn extends AlarmsStrings {
  const _AlarmsStringsEn();

  @override
  String get title => 'Alarms';
  @override
  String get active => 'Active';
  @override
  String get past => 'Past';
  @override
  String get noActive => 'No active alarms';
  @override
  String get noPast => 'No past alarms';
  @override
  String get sinceAccess =>
      'Only alarms raised since you got access are listed';
  @override
  String severity(String code) => switch (code) {
    'critical' => 'Critical',
    'info' => 'Notice',
    _ => 'Warning',
  };
  @override
  String message(
    String property,
    String value,
    String? comparison,
    String? threshold,
  ) => switch ((comparison, threshold)) {
    ('>', final limit?) => '$property is $value, above the limit of $limit',
    ('>=', final limit?) => '$property is $value, at the limit of $limit',
    ('<', final limit?) => '$property is $value, below the limit of $limit',
    ('<=', final limit?) => '$property is $value, at the limit of $limit',
    _ => '$property is out of range: $value',
  };
  @override
  String since(String when) => 'Started $when';
  @override
  String cleared(String from, String to) => '$from to $to, cleared';
  @override
  String get acknowledge => 'Acknowledge';
  @override
  String acknowledgedByUser(String when) =>
      'Acknowledged by an app user · $when';
  @override
  String acknowledgedByStaff(String when) =>
      'Acknowledged by the vendor · $when';
  @override
  String get acknowledged => 'Acknowledged';
  @override
  String get fromNotification => 'The alarm from your notification';
  @override
  String get gone => 'This alarm is no longer there';
  @override
  String get deviceGone => 'This device is no longer in your account';
}
