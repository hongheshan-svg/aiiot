import 'package:flutter/widgets.dart';

import '../../core/i18n/strings.dart';

/// Pushes: their settings, the permission and the banner.
abstract class PushStrings {
  const PushStrings();

  static const all = Strings<PushStrings>({
    'zh': _PushStringsZh(),
    'en': _PushStringsEn(),
  });

  static PushStrings of(BuildContext context) => all.of(context);

  String get title;
  String get enabled;
  String get enabledNote;
  String get unavailable;
  String get unavailableMessage;
  String get allowTitle;
  String get allowMessage;
  String get allow;
  String get notNow;
  String get notAllowed;
  String get notAllowedMessage;
  String get denied;
  String get deniedMessage;
  String get openSettings;
  String get severityTitle;
  String severityChoice(String code);
  String get quiet;
  String get quietStart;
  String get quietEnd;
  String get quietNote;
  String get quietNone;
  String get timeZone;
  String get followPhone;
  String get searchTimeZone;
  String get noTimeZone;
  String get muted;
  String get mutedNone;
  String get unmute;
  String get unnamedDevice;
  String get mute;
  String get muteNote;
  String get muteGatewayNote;
  String banner(String kind);
  String get bannerOpen;
  String get bannerClose;
  String get deviceGone;
}

class _PushStringsZh extends PushStrings {
  const _PushStringsZh();

  @override
  String get title => '通知';
  @override
  String get enabled => '告警推送';
  @override
  String get enabledNote => '设备发生告警时推送到手机';
  @override
  String get unavailable => '此版本的应用还不能接收通知';
  @override
  String get unavailableMessage => '下面的设置属于你的账号，仍可修改。';
  @override
  String get allowTitle => '开启告警通知？';
  @override
  String get allowMessage => '设备发生告警时，我们会发通知提醒你。接下来系统会询问是否允许通知。';
  @override
  String get allow => '继续';
  @override
  String get notNow => '以后再说';
  @override
  String get notAllowed => '这部手机还没有允许通知';
  @override
  String get notAllowedMessage => '允许之后才能收到告警。';
  @override
  String get denied => '系统已关闭本应用的通知';
  @override
  String get deniedMessage => '请到系统设置里打开，否则收不到告警。';
  @override
  String get openSettings => '去系统设置';
  @override
  String get severityTitle => '推送哪些告警';
  @override
  String severityChoice(String code) => switch (code) {
    'critical' => '仅严重',
    'warning' => '警告以上',
    _ => '全部',
  };
  @override
  String get quiet => '免打扰';
  @override
  String get quietStart => '开始';
  @override
  String get quietEnd => '结束';
  @override
  String get quietNote => '严重告警在夜间和免打扰时段也会推送。其他告警在时段结束后汇总通知一次。';
  @override
  String get quietNone => '开始和结束相同，等于没有免打扰时段。';
  @override
  String get timeZone => '时区';
  @override
  String get followPhone => '跟随手机';
  @override
  String get searchTimeZone => '搜索时区';
  @override
  String get noTimeZone => '没有匹配的时区';
  @override
  String get muted => '已静音的设备';
  @override
  String get mutedNone => '没有静音的设备。可在设备信息页里静音某台设备。';
  @override
  String get unmute => '取消静音';
  @override
  String get unnamedDevice => '设备';
  @override
  String get mute => '静音此设备的推送';
  @override
  String get muteNote => '只影响你自己收到的通知';
  @override
  String get muteGatewayNote => '只影响你自己；下挂设备需分别静音';
  @override
  String banner(String kind) => switch (kind) {
    'alarm_repeat' => '有告警仍未确认',
    'alarm_group' => '多台设备发生告警',
    'alarm_summary' => '免打扰期间有告警',
    _ => '收到新告警',
  };
  @override
  String get bannerOpen => '查看';
  @override
  String get bannerClose => '关闭';
  @override
  String get deviceGone => '这台设备已经不在你的账号里';
}

class _PushStringsEn extends PushStrings {
  const _PushStringsEn();

  @override
  String get title => 'Notifications';
  @override
  String get enabled => 'Alarm notifications';
  @override
  String get enabledNote => 'Tell this phone when a device raises an alarm';
  @override
  String get unavailable =>
      'This version of the app cannot receive notifications yet';
  @override
  String get unavailableMessage =>
      'The settings below belong to your account and can still be changed.';
  @override
  String get allowTitle => 'Turn on alarm notifications?';
  @override
  String get allowMessage =>
      'We send a notification when a device raises an alarm. Your phone will now ask whether to allow it.';
  @override
  String get allow => 'Continue';
  @override
  String get notNow => 'Not now';
  @override
  String get notAllowed => 'This phone has not allowed notifications';
  @override
  String get notAllowedMessage => 'Alarms can only reach you once you do.';
  @override
  String get denied => 'Notifications are turned off in the system';
  @override
  String get deniedMessage =>
      'Turn them on in the system settings, or alarms will not reach you.';
  @override
  String get openSettings => 'Open system settings';
  @override
  String get severityTitle => 'Which alarms';
  @override
  String severityChoice(String code) => switch (code) {
    'critical' => 'Critical',
    'warning' => 'Warning+',
    _ => 'All',
  };
  @override
  String get quiet => 'Quiet hours';
  @override
  String get quietStart => 'From';
  @override
  String get quietEnd => 'To';
  @override
  String get quietNote =>
      'Critical alarms still come at night and during quiet hours. The others are summed up once they end.';
  @override
  String get quietNone =>
      'Start and end are the same: there are no quiet hours.';
  @override
  String get timeZone => 'Time zone';
  @override
  String get followPhone => 'Follow the phone';
  @override
  String get searchTimeZone => 'Search time zones';
  @override
  String get noTimeZone => 'No matching time zone';
  @override
  String get muted => 'Muted devices';
  @override
  String get mutedNone =>
      'No muted devices. You can mute a device on its information page.';
  @override
  String get unmute => 'Unmute';
  @override
  String get unnamedDevice => 'Device';
  @override
  String get mute => 'Mute this device';
  @override
  String get muteNote => 'Only changes what you receive';
  @override
  String get muteGatewayNote =>
      'Only for you; mute the devices behind it one by one';
  @override
  String banner(String kind) => switch (kind) {
    'alarm_repeat' => 'An alarm is still not acknowledged',
    'alarm_group' => 'Several devices raised alarms',
    'alarm_summary' => 'Alarms during your quiet hours',
    _ => 'New alarm',
  };
  @override
  String get bannerOpen => 'View';
  @override
  String get bannerClose => 'Dismiss';
  @override
  String get deviceGone => 'This device is no longer in your account';
}
