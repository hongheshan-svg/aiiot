import 'package:flutter/widgets.dart';
import 'package:intl/intl.dart';

import '../../core/i18n/strings.dart';

/// The texts of the home page, of adding a device and of the trends. Those
/// about one device are `DeviceStrings`, worded per product.
abstract class DevicesStrings {
  const DevicesStrings();

  static const all = Strings<DevicesStrings>({
    'zh': _DevicesStringsZh(),
    'en': _DevicesStringsEn(),
  });

  static DevicesStrings of(BuildContext context) => all.of(context);

  String greeting(int hour, String name);
  String onlineCount(int count);
  String get devices;
  String total(int count);
  String shown(int count);
  String get addDevice;
  String get emptyTitle;
  String get addTitle;
  String get codeTitle;
  String get codeHelp;
  String get codeLabel;
  String get nameLabel;
  String get bindAction;
  String get next;
  String get toCode;
  String get paste;
  String get scan;
  String get scanTitle;
  String get scanHint;
  String get scanUnavailable;
  String get scanNoCode;
  String get noCodeYet;
  String get otherDevice;
  String get codeShort;
  String get codeInvalid;
  String get codeExpired;
  String get alreadyBound;
  String bindDevHint(String codes, String expired, String bound);
  String boundTitle(String name);
  String get boundMessage;
  String get leaveTitle;
  String get leaveMessage;
  String get leave;
  String alarmsGoing(int count, String more);
  String get openAlarms;
  String get rangeHour;
  String get rangeDay;
  String get rangeWeek;
  String get rangeMonth;
  String get trendEmpty;
  String get trendNone;
  String trendTruncated(int count);
  String trendSince(String when);
  String trendSummarised(String when);
  String trendBad(int count);
  String get trendGaps;
  String get latest;
  String get lowest;
  String get highest;
  String trendSummary(String name, String latest, String low, String high);
}

class _DevicesStringsZh extends DevicesStrings {
  const _DevicesStringsZh();

  static String _number(int value) =>
      NumberFormat.decimalPattern('zh').format(value);

  @override
  String greeting(int hour, String name) {
    final words = switch (hour) {
      >= 5 && < 11 => '早上好',
      >= 11 && < 14 => '中午好',
      >= 14 && < 18 => '下午好',
      _ => '晚上好',
    };
    return name.isEmpty ? words : '$words，$name';
  }

  @override
  String onlineCount(int count) => '${_number(count)} 台在线';
  @override
  String get devices => '设备';
  @override
  String total(int count) => '全部 ${_number(count)} 台';
  @override
  String shown(int count) => '已显示 ${_number(count)} 台';
  @override
  String get addDevice => '添加设备';
  @override
  String get emptyTitle => '还没有设备';
  @override
  String get addTitle => '添加设备';
  @override
  String get codeTitle => '输入绑定码';
  @override
  String get codeHelp => '输入设备显示或念出的 6 位激活码，或随设备附带的认领码。';
  @override
  String get codeLabel => '绑定码';
  @override
  String get nameLabel => '名称（可不填）';
  @override
  String get bindAction => '绑定';
  @override
  String get next => '下一步';
  @override
  String get toCode => '去输入激活码';
  @override
  String get paste => '粘贴';
  @override
  String get scan => '扫码';
  @override
  String get scanTitle => '扫描二维码';
  @override
  String get scanHint => '对准设备或包装上的二维码';
  @override
  String get scanUnavailable => '打不开相机，请手动输入';
  @override
  String get scanNoCode => '这个二维码里没有绑定码';
  @override
  String get otherDevice => '添加别的设备';
  @override
  String get noCodeYet => '还没有码？';
  @override
  String get codeShort => '请输入 6 位激活码或 20 位认领码';
  @override
  String get codeInvalid => '没有设备在等这个码，请核对';
  @override
  String get codeExpired => '绑定码已过期，请让设备给一个新的';
  @override
  String get alreadyBound => '这台设备已有主人，需要对方先在 App 里移除';
  @override
  String bindDevHint(String codes, String expired, String bound) =>
      '可用绑定码 $codes；$expired 演示已过期，$bound 演示已被绑定。';
  @override
  String boundTitle(String name) => '$name 添加好了';
  @override
  String get boundMessage => '绑定成功，现在可以查看和管理它了。';
  @override
  String get leaveTitle => '要退出吗？';
  @override
  String get leaveMessage => '设备还没有添加完，下次要从头开始。';
  @override
  String get leave => '退出';
  @override
  String alarmsGoing(int count, String more) => '${_number(count)}$more 条告警进行中';
  @override
  String get openAlarms => '告警';
  @override
  String get rangeHour => '1 小时';
  @override
  String get rangeDay => '24 小时';
  @override
  String get rangeWeek => '7 天';
  @override
  String get rangeMonth => '30 天';
  @override
  String get trendEmpty => '这段时间没有数据';
  @override
  String get trendNone => '没有可以画趋势的数据';
  @override
  String trendTruncated(int count) => '数据太多，只显示最新的 ${_number(count)} 个点';
  @override
  String trendSince(String when) => '$when起的记录（此前的看不到）';
  @override
  String trendSummarised(String when) => '数据太多，只汇总了$when起的记录';
  @override
  String trendBad(int count) => '${_number(count)} 次读取失败';
  @override
  String get trendGaps => '断开处是没有数据的时段';
  @override
  String get latest => '最新';
  @override
  String get lowest => '最低';
  @override
  String get highest => '最高';
  @override
  String trendSummary(String name, String latest, String low, String high) =>
      '$name的趋势图，最新 $latest，最低 $low，最高 $high';
}

class _DevicesStringsEn extends DevicesStrings {
  const _DevicesStringsEn();

  static String _number(int value) =>
      NumberFormat.decimalPattern('en').format(value);

  @override
  String greeting(int hour, String name) {
    final words = switch (hour) {
      >= 5 && < 12 => 'Good morning',
      >= 12 && < 18 => 'Good afternoon',
      _ => 'Good evening',
    };
    return name.isEmpty ? words : '$words, $name';
  }

  @override
  String onlineCount(int count) => '${_number(count)} online';
  @override
  String get devices => 'Devices';
  @override
  String total(int count) => '${_number(count)} in total';
  @override
  String shown(int count) => '${_number(count)} shown';
  @override
  String get addDevice => 'Add a device';
  @override
  String get emptyTitle => 'No devices yet';
  @override
  String get addTitle => 'Add a device';
  @override
  String get codeTitle => 'Enter the code';
  @override
  String get codeHelp =>
      'Enter the 6-digit activation code the device shows or reads out, or the claim code that came with it.';
  @override
  String get codeLabel => 'Code';
  @override
  String get nameLabel => 'Name (optional)';
  @override
  String get bindAction => 'Add';
  @override
  String get next => 'Next';
  @override
  String get toCode => 'Enter the code';
  @override
  String get paste => 'Paste';
  @override
  String get scan => 'Scan';
  @override
  String get scanTitle => 'Scan a QR code';
  @override
  String get scanHint => 'Point at the QR code on the device or its box';
  @override
  String get scanUnavailable =>
      "The camera can't be opened; type the code instead";
  @override
  String get scanNoCode => 'This QR code holds no code';
  @override
  String get otherDevice => 'Add another kind of device';
  @override
  String get noCodeYet => 'No code yet?';
  @override
  String get codeShort => 'Enter the 6-digit or the 20-character code';
  @override
  String get codeInvalid => 'No device is waiting with this code. Check it.';
  @override
  String get codeExpired =>
      'This code has expired. Get a new one from the device.';
  @override
  String get alreadyBound =>
      'This device has an owner. They need to remove it in their app first.';
  @override
  String bindDevHint(String codes, String expired, String bound) =>
      'Working codes: $codes. $expired acts expired, $bound acts already added.';
  @override
  String boundTitle(String name) => '$name is added';
  @override
  String get boundMessage => 'All set. You can see and manage it now.';
  @override
  String get leaveTitle => 'Leave?';
  @override
  String get leaveMessage =>
      "The device isn't added yet; you will have to start over.";
  @override
  String get leave => 'Leave';
  @override
  String alarmsGoing(int count, String more) => count == 1 && more.isEmpty
      ? '1 active alarm'
      : '${_number(count)}$more active alarms';
  @override
  String get openAlarms => 'Alarms';
  @override
  String get rangeHour => '1 hour';
  @override
  String get rangeDay => '24 hours';
  @override
  String get rangeWeek => '7 days';
  @override
  String get rangeMonth => '30 days';
  @override
  String get trendEmpty => 'No data in this period';
  @override
  String get trendNone => 'Nothing here has a trend to draw';
  @override
  String trendTruncated(int count) =>
      'Too much data: only the newest ${_number(count)} points are shown';
  @override
  String trendSince(String when) =>
      'Records since $when; earlier ones are not visible to you';
  @override
  String trendSummarised(String when) =>
      'Too much data: only records since $when are summarised';
  @override
  String trendBad(int count) => '${_number(count)} failed readings';
  @override
  String get trendGaps => 'Breaks in the line are times without data';
  @override
  String get latest => 'Latest';
  @override
  String get lowest => 'Lowest';
  @override
  String get highest => 'Highest';
  @override
  String trendSummary(String name, String latest, String low, String high) =>
      'Trend of $name: latest $latest, lowest $low, highest $high';
}
