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

  // The toy's page
  String get detailTitle;
  String get detailNotFound;
  String battery(String percent);
  String lastSeen(String when);
  String get more;
  String get deviceInfo;
  String get character;
  String get conversations;
  String get servicesTitle;
  String get firmwareTitle;
  String get updateAvailable;
  String get upgrading;
  String get upgradeScheduled;
  String get ownerOnly;
  String get disabledNote;
  String get appliesLater;
  String get waitingToConfirm;
  String get sending;
  String get notApplied;

  /// Why a change was given up, by the code of the contract; [notApplied] for a
  /// code this version does not know.
  String failure(String code);
  String get unknownValue;
  String get switchOn;
  String get switchOff;
  String get textValueLabel;

  // Device information
  String get nameField;
  String get saved;
  String get serialNumber;
  String get hardwareAddress;
  String get model;
  String get firmwareRow;
  String get activatedAt;
  String get lastSeenAt;
  String get copied;
  String get copyHint;
  String get unbind;
  String unbindOwner(String name);
  String unbindMember(String name);
  String get unbindConfirm;
  String get unbound;

  // Functions
  String get noServices;
  String get servicesOffline;
  String get serviceUnsupported;
  String get run;
  String runTitle(String name);
  String get serviceDone;
  String get serviceUncertain;
  String get serviceRefused;
  String serviceRunning(String name);
  String rangeHint(String min, String max);
  String get fieldRequired;
  String get fieldInvalid;

  // Firmware
  String get upgrade;
  String get upgradeTitle;
  String get upgradeMessage;
  String get upgradeOffline;
  String get firmwareOwnerUpgrades;

  // Voice lock
  String get voiceLock;
  String get lockIntro;
  String get lockOffName;
  String get lockSoftName;
  String get lockStrictName;
  String get lockOffHelp;
  String get lockSoftHelp;
  String get lockStrictHelp;
  String get lockNeedsVoice;
  String get lockOff;
  String get strictWarningTitle;
  String get strictWarning;
  String get strictTitle;
  String get strictMessage;
  String get strictConfirm;
  String get familyMembers;

  /// [count] is formatted already.
  String enrolledCount(String count);
  String get firmwareNone;
  String get firmwareLatest;
  String get firmwareAvailable;
  String get firmwareForced;
  String get firmwarePending;
  String get firmwareDownloading;
  String get firmwareSucceeded;
  String get firmwareFailed;
  String get currentVersion;
  String get newVersion;
  String get size;
  String megabytes(String value);
  String get releaseNotes;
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
  String get detailNotFound => '设备不存在或无权访问';
  @override
  String battery(String percent) => '电量 $percent';
  @override
  String lastSeen(String when) => '上次联系 $when';
  @override
  String get more => '更多';
  @override
  String get deviceInfo => '设备信息';
  @override
  String get character => '角色与声音';
  @override
  String get conversations => '聊天记录';
  @override
  String get servicesTitle => '设备功能';
  @override
  String get firmwareTitle => '固件版本';
  @override
  String get updateAvailable => '有新版本';
  @override
  String get upgrading => '升级中';
  @override
  String get upgradeScheduled => '已安排升级';
  @override
  String get ownerOnly => '只有绑定玩具的家长能改名字和换角色。';
  @override
  String get disabledNote => '这台玩具已被停用，暂时不能调整。请联系客服。';
  @override
  String get appliesLater => '下次说话时生效';
  @override
  String get waitingToConfirm => '等玩具确认';
  @override
  String get sending => '正在发送…';
  @override
  String get notApplied => '玩具没有执行这次改动';
  @override
  String failure(String code) => switch (code) {
    'link_not_encrypted' => '连接没有加密，改动没有发送',
    'unsupported' => '这台玩具不支持这项改动',
    'invalid_arguments' || 'tool_failed' => '玩具拒绝了这次改动',
    'mismatch' => '玩具显示的是另一个值',
    'no_reply' ||
    'no_answer' ||
    'connection_lost' ||
    'platform_error' => '没有收到玩具的回应，改动可能没有生效',
    'expired' => '玩具太久没上线，改动已作废',
    'cancelled' => '改动已被客服撤回',
    _ => notApplied,
  };
  @override
  String get unknownValue => '—';
  @override
  String get switchOn => '开';
  @override
  String get switchOff => '关';
  @override
  String get textValueLabel => '新的内容';

  @override
  String get nameField => '设备名称';
  @override
  String get saved => '保存成功';
  @override
  String get serialNumber => '序列号';
  @override
  String get hardwareAddress => '硬件地址';
  @override
  String get model => '产品';
  @override
  String get firmwareRow => '固件版本';
  @override
  String get activatedAt => '激活时间';
  @override
  String get lastSeenAt => '最近在线';
  @override
  String get copied => '已复制';
  @override
  String get copyHint => '长按可复制';
  @override
  String get unbind => '解绑玩具';
  @override
  String unbindOwner(String name) =>
      '确定解绑“$name”吗？这台玩具的聊天记录和设置会一起删除，不能恢复；玩具要重新添加才能使用。';
  @override
  String unbindMember(String name) => '确定从你的账号移除“$name”吗？主人和其他成员不受影响。';
  @override
  String get unbindConfirm => '解绑';
  @override
  String get unbound => '已解绑';

  @override
  String get noServices => '这台玩具没有可以在这里使用的功能';
  @override
  String get servicesOffline => '玩具现在不在线，唤醒它之后才能使用这些功能。下拉可以刷新。';
  @override
  String get serviceUnsupported => 'App 暂时不能使用这个功能';
  @override
  String get run => '执行';
  @override
  String runTitle(String name) => '执行“$name”？';
  @override
  String get serviceDone => '已完成';
  @override
  String get serviceUncertain => '没有收到结果，操作可能已经生效。请看一下玩具，再决定要不要重试';
  @override
  String get serviceRefused => '玩具没能完成这个操作';
  @override
  String serviceRunning(String name) => '正在执行“$name”，最多等 10 秒';
  @override
  String rangeHint(String min, String max) => '$min 到 $max';
  @override
  String get fieldRequired => '请填写这一项';
  @override
  String get fieldInvalid => '请检查填写的内容';

  @override
  String get firmwareNone => '这台玩具暂时没有版本信息';
  @override
  String get firmwareLatest => '已是最新版本';
  @override
  String get firmwareAvailable => '有新版本。点“升级”后，玩具会自动下载安装，请保持联网和电量充足。';
  @override
  String get firmwareForced => '这是一个重要更新，玩具会自动安装，请保持联网和电量充足。';
  @override
  String get firmwarePending => '已安排升级。玩具下次启动时安装；想现在就装，把玩具关机再开机。';
  @override
  String get firmwareDownloading => '正在升级，请不要关机';
  @override
  String get firmwareSucceeded => '升级完成，正在等玩具报告新版本';
  @override
  String get firmwareFailed => '升级没有成功。请确认玩具已联网、电量充足，再试一次。';
  @override
  String get currentVersion => '当前版本';
  @override
  String get newVersion => '新版本';
  @override
  String get size => '大小';
  @override
  String megabytes(String value) => '$value MB';
  @override
  String get releaseNotes => '更新说明';
  @override
  String get upgrade => '升级';
  @override
  String get upgradeTitle => '升级玩具';
  @override
  String get upgradeMessage => '安装时请不要关机。';
  @override
  String get upgradeOffline => '玩具现在不在线，联网并启动后才会安装';
  @override
  String get firmwareOwnerUpgrades => '有新版本。只有玩具的主人可以升级。';
  @override
  String get voiceLock => '只回应登记过的人';
  @override
  String get lockIntro => '打开后，玩具会先听出说话的是不是登记过的家庭成员。回应可能比平时慢一点。';
  @override
  String get lockOffName => '关闭';
  @override
  String get lockSoftName => '宽松';
  @override
  String get lockStrictName => '严格';
  @override
  String get lockOffHelp => '谁说话玩具都回应。';
  @override
  String get lockSoftHelp => '认不出的声音按客人对待：可以聊天，但没有个人记忆，也不能改设置。';
  @override
  String get lockStrictHelp => '认不出的声音，玩具完全不回应。';
  @override
  String get lockNeedsVoice => '先录入至少一位家庭成员的声音，才能打开。';
  @override
  String get lockOff => '这项功能目前没有开放';
  @override
  String get strictWarningTitle => '严格模式可能不理孩子';
  @override
  String get strictWarning =>
      '孩子的声音变化大、说话短，容易认不出。认不出时玩具不会回应，孩子可能以为玩具坏了。建议先用宽松模式。';
  @override
  String get strictTitle => '使用严格模式？';
  @override
  String get strictMessage => '认不出的声音玩具不会回应，包括没认出来的孩子。';
  @override
  String get strictConfirm => '使用严格模式';
  @override
  String get familyMembers => '家庭成员';
  @override
  String enrolledCount(String count) => '已录入 $count 人';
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
  String get detailNotFound =>
      "This device doesn't exist or you don't have access to it";
  @override
  String battery(String percent) => 'Battery $percent';
  @override
  String lastSeen(String when) => 'Last heard from $when';
  @override
  String get more => 'More';
  @override
  String get deviceInfo => 'Device information';
  @override
  String get character => 'Character and voice';
  @override
  String get conversations => 'Conversations';
  @override
  String get servicesTitle => 'Functions';
  @override
  String get firmwareTitle => 'Firmware';
  @override
  String get updateAvailable => 'Update available';
  @override
  String get upgrading => 'Updating';
  @override
  String get upgradeScheduled => 'Scheduled';
  @override
  String get ownerOnly =>
      'Only the parent who added this toy can rename it or change its '
      'character.';
  @override
  String get disabledNote =>
      "This toy has been disabled, so it can't be adjusted. Contact support.";
  @override
  String get appliesLater => 'Applies next time it talks';
  @override
  String get waitingToConfirm => 'Waiting for the toy';
  @override
  String get sending => 'Sending…';
  @override
  String get notApplied => "The toy didn't apply the change";
  @override
  String failure(String code) => switch (code) {
    'link_not_encrypted' =>
      "The connection isn't encrypted, so nothing was sent",
    'unsupported' => "This toy can't make that change",
    'invalid_arguments' || 'tool_failed' => 'The toy refused the change',
    'mismatch' => 'The toy shows a different value',
    'no_reply' || 'no_answer' || 'connection_lost' || 'platform_error' =>
      'No answer from the toy; the change may not have happened',
    'expired' => 'The toy stayed offline too long; the change was dropped',
    'cancelled' => 'Support took the change back',
    _ => notApplied,
  };
  @override
  String get unknownValue => '—';
  @override
  String get switchOn => 'On';
  @override
  String get switchOff => 'Off';
  @override
  String get textValueLabel => 'New value';

  @override
  String get nameField => 'Toy name';
  @override
  String get saved => 'Saved';
  @override
  String get serialNumber => 'Serial number';
  @override
  String get hardwareAddress => 'Hardware address';
  @override
  String get model => 'Product';
  @override
  String get firmwareRow => 'Firmware';
  @override
  String get activatedAt => 'Activated';
  @override
  String get lastSeenAt => 'Last online';
  @override
  String get copied => 'Copied';
  @override
  String get copyHint => 'Press and hold to copy';
  @override
  String get unbind => 'Remove this toy';
  @override
  String unbindOwner(String name) =>
      'Remove "$name"? Its chat history and settings are deleted and cannot be '
      'restored. The toy has to be added again before it can be used.';
  @override
  String unbindMember(String name) =>
      'Remove "$name" from your account? The owner and others keep it.';
  @override
  String get unbindConfirm => 'Remove';
  @override
  String get unbound => 'Toy removed';

  @override
  String get noServices => 'This toy has nothing you can run from here';
  @override
  String get servicesOffline =>
      'The toy is offline. Wake it up to use these. Pull down to refresh.';
  @override
  String get serviceUnsupported => "The app can't run this one yet";
  @override
  String get run => 'Run';
  @override
  String runTitle(String name) => 'Run "$name"?';
  @override
  String get serviceDone => 'Done';
  @override
  String get serviceUncertain =>
      'No result came back, but it may have happened. Check the toy before '
      'trying again.';
  @override
  String get serviceRefused => "The toy couldn't finish that";
  @override
  String serviceRunning(String name) =>
      'Running "$name"; this can take 10 seconds';
  @override
  String rangeHint(String min, String max) => '$min to $max';
  @override
  String get fieldRequired => 'Fill this in';
  @override
  String get fieldInvalid => 'Check what you entered';

  @override
  String get firmwareNone => 'No version information for this toy yet';
  @override
  String get firmwareLatest => 'This is the latest version';
  @override
  String get firmwareAvailable =>
      'A new version is available. Tap Update and the toy downloads and installs it. Keep it online and charged.';
  @override
  String get firmwareForced =>
      'This is an important update and the toy installs it by itself. Keep it '
      'online and charged.';
  @override
  String get firmwarePending =>
      'Update scheduled. The toy installs it when it next starts; to do it '
      'now, turn the toy off and on again.';
  @override
  String get firmwareDownloading => "Updating. Don't turn the toy off.";
  @override
  String get firmwareSucceeded =>
      'Updated. Waiting for the toy to report its new version.';
  @override
  String get firmwareFailed =>
      "The update didn't finish. Check that the toy is online and charged, then try again.";
  @override
  String get currentVersion => 'Current version';
  @override
  String get newVersion => 'New version';
  @override
  String get size => 'Size';
  @override
  String megabytes(String value) => '$value MB';
  @override
  String get releaseNotes => "What's new";
  @override
  String get upgrade => 'Update';
  @override
  String get upgradeTitle => 'Update the toy';
  @override
  String get upgradeMessage => "Don't turn it off while it installs.";
  @override
  String get upgradeOffline =>
      "The toy is offline. It installs once it's online and started.";
  @override
  String get firmwareOwnerUpgrades =>
      "A new version is available. Only the toy's owner can update it.";
  @override
  String get voiceLock => 'Answer only enrolled people';
  @override
  String get lockIntro =>
      'When on, the toy first checks whether the speaker is an enrolled family '
      'member. It may answer a little more slowly.';
  @override
  String get lockOffName => 'Off';
  @override
  String get lockSoftName => 'Relaxed';
  @override
  String get lockStrictName => 'Strict';
  @override
  String get lockOffHelp => 'The toy answers anyone.';
  @override
  String get lockSoftHelp =>
      'Unrecognised voices are treated as guests: the toy chats, but keeps no '
      "personal memory and they can't change settings.";
  @override
  String get lockStrictHelp => "The toy doesn't answer unrecognised voices.";
  @override
  String get lockNeedsVoice =>
      "Enrol at least one family member's voice to turn this on.";
  @override
  String get lockOff => "This feature isn't available right now";
  @override
  String get strictWarningTitle => 'Strict mode may ignore your child';
  @override
  String get strictWarning =>
      "Children's voices vary a lot and they speak in short bursts, so they are "
      "easy to miss. The toy then stays silent and the child may think it's "
      'broken. We suggest trying relaxed mode first.';
  @override
  String get strictTitle => 'Use strict mode?';
  @override
  String get strictMessage =>
      "The toy won't answer voices it doesn't recognise, including a child's it "
      'failed to recognise.';
  @override
  String get strictConfirm => 'Use strict mode';
  @override
  String get familyMembers => 'Family members';
  @override
  String enrolledCount(String count) => '$count enrolled';
}
