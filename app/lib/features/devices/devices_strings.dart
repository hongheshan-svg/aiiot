import 'package:flutter/widgets.dart';

import '../../core/i18n/strings.dart';

abstract class DevicesStrings {
  const DevicesStrings();

  static const all = Strings<DevicesStrings>(
    zh: _DevicesStringsZh(),
    en: _DevicesStringsEn(),
  );

  static DevicesStrings of(BuildContext context) => all.of(context);

  // List
  String greeting(int hour, String name);
  String overview(int total, int online);
  String get addDevice;
  String get emptyTitle;
  String get emptyMessage;
  String get online;
  String get offline;
  String offlineSince(String time);
  String get disabled;
  String playing(String agent);

  // Bind
  String get bindTitle;
  String get bindHeadline;
  String get bindHelp;
  String get activationCode;
  String get nameLabel;
  String get nameHint;
  String get bindAction;
  String get notConnected;
  String get setUpWifi;
  String get codeInvalid;
  String get codeExpired;
  String get alreadyBound;
  String bindDevHint(String codes, String expired, String bound);
  String boundTitle(String name);
  String get boundMessage;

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

  @override
  String greeting(int hour, String name) => switch (hour) {
    >= 5 && < 11 => '早上好，$name',
    >= 11 && < 14 => '中午好，$name',
    >= 14 && < 18 => '下午好，$name',
    _ => '晚上好，$name',
  };
  @override
  String overview(int total, int online) =>
      online == 0 ? '$total 个玩具都在休息' : '$total 个玩具，$online 个在线';
  @override
  String get addDevice => '添加玩具';
  @override
  String get emptyTitle => '还没有玩具';
  @override
  String get emptyMessage => '给玩具通电联网后，它会念出 6 位激活码，输入就能绑定。';
  @override
  String get online => '在线';
  @override
  String get offline => '离线';
  @override
  String offlineSince(String time) => '离线 · $time';
  @override
  String get disabled => '已停用';
  @override
  String playing(String agent) => '正在扮演 $agent';
  @override
  String get bindTitle => '添加玩具';
  @override
  String get bindHeadline => '输入激活码';
  @override
  String get bindHelp => '玩具联网后会念出 6 位数字。没听清的话，再唤醒它一次。';
  @override
  String get activationCode => '6 位激活码';
  @override
  String get nameLabel => '给它起个名字（选填）';
  @override
  String get nameHint => '例如：小满的熊';
  @override
  String get bindAction => '绑定';
  @override
  String get notConnected => '玩具还没联网？';
  @override
  String get setUpWifi => '去设置 Wi-Fi';
  @override
  String get codeInvalid => '没有玩具在等这个激活码，请核对数字';
  @override
  String get codeExpired => '激活码已过期。重启玩具，它会念出新的激活码';
  @override
  String get alreadyBound => '这个玩具已有主人，需要对方先在 App 里解绑';
  @override
  String bindDevHint(String codes, String expired, String bound) =>
      '可用激活码 $codes；$expired 演示已过期，$bound 演示已被绑定，其他数字视为不存在。';
  @override
  String boundTitle(String name) => '$name 来啦！';
  @override
  String get boundMessage => '绑定成功。现在就可以和它说话了。';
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

  @override
  String greeting(int hour, String name) => switch (hour) {
    >= 5 && < 12 => 'Good morning, $name',
    >= 12 && < 18 => 'Good afternoon, $name',
    _ => 'Good evening, $name',
  };
  @override
  String overview(int total, int online) {
    final toys = total == 1 ? '1 toy' : '$total toys';
    return online == 0 ? '$toys, all resting' : '$toys, $online online';
  }

  @override
  String get addDevice => 'Add a toy';
  @override
  String get emptyTitle => 'No toys yet';
  @override
  String get emptyMessage =>
      'Turn the toy on and connect it to Wi-Fi. It reads out a 6-digit code; '
      'enter it here to add the toy.';
  @override
  String get online => 'Online';
  @override
  String get offline => 'Offline';
  @override
  String offlineSince(String time) => 'Offline · $time';
  @override
  String get disabled => 'Disabled';
  @override
  String playing(String agent) => 'Playing $agent';
  @override
  String get bindTitle => 'Add a toy';
  @override
  String get bindHeadline => 'Enter the activation code';
  @override
  String get bindHelp =>
      'Once online, the toy reads out six digits. Wake it again to hear them '
      'once more.';
  @override
  String get activationCode => '6-digit activation code';
  @override
  String get nameLabel => 'Give it a name (optional)';
  @override
  String get nameHint => "For example, Leo's bear";
  @override
  String get bindAction => 'Add';
  @override
  String get notConnected => 'Toy not online yet?';
  @override
  String get setUpWifi => 'Set up Wi-Fi';
  @override
  String get codeInvalid =>
      'No toy is waiting with this code. Check the digits.';
  @override
  String get codeExpired =>
      'This code has expired. Restart the toy to hear a new one.';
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
  String get boundMessage => 'All set. Say hello to it now.';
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
