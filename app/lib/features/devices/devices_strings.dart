import 'package:flutter/widgets.dart';
import 'package:intl/intl.dart';

import '../../core/i18n/strings.dart';

abstract class DevicesStrings {
  const DevicesStrings();

  static const all = Strings<DevicesStrings>({
    'zh': _DevicesStringsZh(),
    'en': _DevicesStringsEn(),
  });

  static DevicesStrings of(BuildContext context) => all.of(context);

  // List
  String greeting(int hour, String name);
  String onlineCount(int count);
  String get devices;
  String total(int count);
  String shown(int count);
  String get addDevice;
  String get emptyTitle;
  String get online;
  String get offline;
  String get inactive;
  String get disabled;

  // Add a toy
  String get addTitle;
  String get bindTitle;
  String get turnOnTitle;
  String get turnOnHelp;
  String get newToy;
  String get newToyHelp;
  String get usedToy;
  String get usedToyHelp;
  String get next;
  String get alreadyOnline;
  String get guideTitle;
  String get guideHelp;
  List<String> guideSteps(String hotspotPrefix, String portalAddress);
  String get guideNote;
  String get toCode;
  String get bindHelp;
  String get activationCode;
  String get nameLabel;
  String get bindAction;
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

  // Placeholders
  String get detailTitle;
  String get detailPlaceholder;
  String get servicesTitle;
  String get servicesPlaceholder;
  String get firmwareTitle;
  String get firmwarePlaceholder;
  String get conversations;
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
  String get online => '在线';
  @override
  String get offline => '离线';
  @override
  String get inactive => '未激活';
  @override
  String get disabled => '已禁用';
  @override
  String get addTitle => '添加玩具';
  @override
  String get bindTitle => '绑定 AI 玩具';
  @override
  String get turnOnTitle => '打开玩具';
  @override
  String get turnOnHelp => '把玩具放在手机旁边，按下面做';
  @override
  String get newToy => '新玩具';
  @override
  String get newToyHelp => '打开开关，等它开口说话';
  @override
  String get usedToy => '连过 WiFi 的玩具';
  @override
  String get usedToyHelp => '长按按键 5 秒，听到它说话再松手';
  @override
  String get next => '下一步';
  @override
  String get alreadyOnline => '玩具已经连上 WiFi？输入激活码';
  @override
  String get guideTitle => '用玩具热点连 WiFi';
  @override
  String get guideHelp => 'App 不能替你完成这种方式，要用手机浏览器来做。';
  @override
  List<String> guideSteps(String hotspotPrefix, String portalAddress) => [
    '让玩具进入热点配网，听它念出热点名称',
    if (hotspotPrefix.isEmpty)
      '在手机的 WiFi 设置里，连接玩具念出的那个热点'
    else
      '在手机的 WiFi 设置里，连接名称以 $hotspotPrefix 开头的热点',
    '打开手机浏览器，输入 $portalAddress，选 WiFi 并填密码',
    '玩具连上后会念 6 位激活码。让手机回到平时的网络，再来输入',
  ];
  @override
  String get guideNote => '没有你的 WiFi？玩具只支持 2.4G，请在路由器打开 2.4G。';
  @override
  String get toCode => '去输入激活码';
  @override
  String get bindHelp => '打开玩具并连上网络，它会念出 6 位激活码。只有绑定的人能看聊天记录和改设置。';
  @override
  String get activationCode => '6 位激活码';
  @override
  String get nameLabel => '玩具名称（可不填）';
  @override
  String get bindAction => '绑定';
  @override
  String get codeShort => '请输入 6 位数字';
  @override
  String get codeInvalid => '没有玩具在等这个激活码，请核对数字';
  @override
  String get codeExpired => '激活码已过期，请让玩具重新念一个';
  @override
  String get alreadyBound => '这个玩具已有主人，需要对方先在 App 里解绑';
  @override
  String bindDevHint(String codes, String expired, String bound) =>
      '可用激活码 $codes；$expired 演示已过期，$bound 演示已被绑定，其他数字视为不存在。';
  @override
  String boundTitle(String name) => '$name 来啦！';
  @override
  String get boundMessage => '绑定成功。以后可以在设备详情的“角色与声音”里给它换角色。';
  @override
  String get leaveTitle => '要退出吗？';
  @override
  String get leaveMessage => '玩具还没有设置好，下次要从头开始。';
  @override
  String get leave => '退出';

  @override
  String get detailTitle => '设备详情';
  @override
  String get detailPlaceholder => '这里会显示音量等属性、当前角色，也可以改名、换角色和解绑。';
  @override
  String get servicesTitle => '设备功能';
  @override
  String get servicesPlaceholder => '这里会列出玩具支持的功能，可以直接调用。';
  @override
  String get firmwareTitle => '固件版本';
  @override
  String get firmwarePlaceholder => '这里会显示当前版本和可升级的版本。';
  @override
  String get conversations => '对话记录';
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
  String get online => 'Online';
  @override
  String get offline => 'Offline';
  @override
  String get inactive => 'Not activated';
  @override
  String get disabled => 'Disabled';
  @override
  String get addTitle => 'Add a toy';
  @override
  String get bindTitle => 'Add your AI toy';
  @override
  String get turnOnTitle => 'Turn the toy on';
  @override
  String get turnOnHelp => 'Keep it next to your phone and follow along';
  @override
  String get newToy => 'A new toy';
  @override
  String get newToyHelp => 'Switch it on and wait until it speaks';
  @override
  String get usedToy => 'A toy that was on Wi-Fi before';
  @override
  String get usedToyHelp => 'Hold the button for 5 seconds, until it speaks';
  @override
  String get next => 'Next';
  @override
  String get alreadyOnline => 'Toy already on Wi-Fi? Enter the code';
  @override
  String get guideTitle => "Connect through the toy's hotspot";
  @override
  String get guideHelp =>
      "The app can't do this for you; use your phone's browser.";
  @override
  List<String> guideSteps(String hotspotPrefix, String portalAddress) => [
    'Put the toy in hotspot setup and listen for the hotspot name',
    if (hotspotPrefix.isEmpty)
      "In your phone's Wi-Fi settings, join the hotspot the toy named"
    else
      "In your phone's Wi-Fi settings, join the hotspot whose name starts "
          'with $hotspotPrefix',
    'Open the browser, enter $portalAddress, choose your Wi-Fi and type its '
        'password',
    'Once connected the toy reads a 6-digit code. Switch your phone back to '
        'its usual network, then enter it here',
  ];
  @override
  String get guideNote =>
      'Wi-Fi not listed? The toy only uses 2.4 GHz; turn it on in the router.';
  @override
  String get toCode => 'Enter the code';
  @override
  String get bindHelp =>
      'Turn the toy on and connect it; it reads out a 6-digit code. Only the '
      'person who adds it can read its conversations and change its settings.';
  @override
  String get activationCode => '6-digit activation code';
  @override
  String get nameLabel => 'Toy name (optional)';
  @override
  String get bindAction => 'Add';
  @override
  String get codeShort => 'Enter all 6 digits';
  @override
  String get codeInvalid =>
      'No toy is waiting with this code. Check the digits.';
  @override
  String get codeExpired =>
      'This code has expired. Let the toy read a new one.';
  @override
  String get alreadyBound =>
      'This toy has an owner. They need to remove it in their app first.';
  @override
  String bindDevHint(String codes, String expired, String bound) =>
      'Working codes: $codes. $expired acts expired, $bound acts already '
      'added; anything else is unknown.';
  @override
  String boundTitle(String name) => '$name is here!';
  @override
  String get boundMessage =>
      'All set. You can change its character on the device page.';
  @override
  String get leaveTitle => 'Leave?';
  @override
  String get leaveMessage =>
      "The toy isn't set up yet; you will have to start over.";
  @override
  String get leave => 'Leave';

  @override
  String get detailTitle => 'Device';
  @override
  String get detailPlaceholder =>
      'Properties such as volume, the current character, renaming, changing '
      'character and removing the toy will be here.';
  @override
  String get servicesTitle => 'Functions';
  @override
  String get servicesPlaceholder =>
      'What the toy can do will be listed here, ready to run.';
  @override
  String get firmwareTitle => 'Firmware';
  @override
  String get firmwarePlaceholder =>
      'The current and the available version will be shown here.';
  @override
  String get conversations => 'Conversations';
}
