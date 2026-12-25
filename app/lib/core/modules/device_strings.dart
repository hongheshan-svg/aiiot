// The words of the pages about one device. They are worded around what the
// server calls the thing; a module replaces what reads better its own way.

import 'package:flutter/widgets.dart';
import 'package:intl/intl.dart';

import '../api/api.dart';

/// Product words fit for the middle of a sentence; English ones are lowercased.
class DeviceWords {
  const DeviceWords({required this.thing, required this.unbind});

  factory DeviceWords.of(ProductDisplay display) =>
      DeviceWords(thing: display.words.thing, unbind: display.words.unbind);

  /// Such as "Meter".
  final String thing;

  /// Such as "Remove the meter".
  final String unbind;
}

abstract class DeviceStrings {
  const DeviceStrings(this.words);

  /// Neutral words in the language of [locale].
  factory DeviceStrings.generic(Locale locale, DeviceWords words) =>
      locale.languageCode == 'zh'
      ? DeviceStringsZh(words)
      : DeviceStringsEn(words);

  static String partUnavailable(Locale locale) =>
      locale.languageCode == 'zh' ? '这部分暂时显示不了' : "This part can't be shown";

  final DeviceWords words;

  // State
  String get online;
  String get offline;
  String get inactive;
  String get disabled;
  String lastSeen(String when);

  // The device page
  String get detailTitle;
  String get detailNotFound;
  String battery(String percent);
  String get more;
  String get deviceInfo;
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

  /// Another text than the general one for [error], or null.
  String? errorText(ApiException error) => null;
  String get unknownValue;
  String get switchOn;
  String get switchOff;
  String get textValueLabel;

  // Asking first
  String get confirm;
  String confirmWrite(String name, String value);
  String confirmWriteMessage(String device);

  // Sections, readings and alarms
  String get advanced;
  String get advancedNote;
  String get readings;
  String get noReadings;
  String readAt(String when);
  String dataFrom(String when);
  String get staleValues;
  String get uncertain;
  String get activeAlarms;
  String get noActiveAlarms;
  String get allAlarms;
  String get trends;
  String get childDevices;
  String get noChildDevices;
  String childCount(int count);
  String address(String address);
  String get behindGateway;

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
  String get unbind => words.unbind;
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

class DeviceStringsZh extends DeviceStrings {
  const DeviceStringsZh(super.words);

  String get thing => words.thing;

  @override
  String get online => '在线';
  @override
  String get offline => '离线';
  @override
  String get inactive => '未激活';
  @override
  String get disabled => '已禁用';
  @override
  String lastSeen(String when) => '上次联系 $when';

  @override
  String get detailTitle => '设备详情';
  @override
  String get detailNotFound => '设备不存在或无权访问';
  @override
  String battery(String percent) => '电量 $percent';
  @override
  String get more => '更多';
  @override
  String get deviceInfo => '设备信息';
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
  String get ownerOnly => '只有绑定这台$thing的人能改名和确认告警。';
  @override
  String get disabledNote => '这台$thing已被停用，暂时不能调整。请联系客服。';
  @override
  String get appliesLater => '上线后生效';
  @override
  String get waitingToConfirm => '等$thing确认';
  @override
  String get sending => '正在发送…';
  @override
  String get notApplied => '$thing没有执行这次改动';
  @override
  String failure(String code) => switch (code) {
    'link_not_encrypted' => '连接没有加密，改动没有发送',
    'unsupported' => '这台$thing不支持这项改动',
    'invalid_arguments' || 'tool_failed' => '$thing拒绝了这次改动',
    'mismatch' => '$thing显示的是另一个值',
    'no_reply' ||
    'no_answer' ||
    'connection_lost' ||
    'platform_error' => '没有收到$thing的回应，改动可能没有生效',
    'expired' => '$thing太久没上线，改动已作废',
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
  String get confirm => '确认';
  @override
  String confirmWrite(String name, String value) => '把“$name”改为 $value？';
  @override
  String confirmWriteMessage(String device) => '这会改变“$device”的实际运行状态。';

  @override
  String get advanced => '高级功能';
  @override
  String get advancedNote => '这些功能没有名称，一般只在调试时使用。';
  @override
  String get readings => '读数';
  @override
  String get noReadings => '还没有数据';
  @override
  String readAt(String when) => '$when读取';
  @override
  String dataFrom(String when) => '数据更新于 $when';
  @override
  String get staleValues => '$thing离线，显示的是离线前的数据。';
  @override
  String get uncertain => '数值可疑';
  @override
  String get activeAlarms => '进行中的告警';
  @override
  String get noActiveAlarms => '没有进行中的告警';
  @override
  String get allAlarms => '告警记录';
  @override
  String get trends => '趋势';
  @override
  String get childDevices => '下挂设备';
  @override
  String get noChildDevices => '还没有下挂设备';
  @override
  String childCount(int count) =>
      '下挂 ${NumberFormat.decimalPattern('zh').format(count)} 台';
  @override
  String address(String address) => '地址 $address';
  @override
  String get behindGateway => '它接在网关后面，跟随网关一起添加和移除。';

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
  String unbindOwner(String name) => '确定移除“$name”吗？它会从你的账号里删除，要重新添加才能查看和控制。';
  @override
  String unbindMember(String name) => '确定从你的账号移除“$name”吗？主人和其他成员不受影响。';
  @override
  String get unbindConfirm => '移除';
  @override
  String get unbound => '已移除';

  @override
  String get noServices => '这台$thing没有可以在这里使用的功能';
  @override
  String get servicesOffline => '$thing现在不在线，上线之后才能使用这些功能。下拉可以刷新。';
  @override
  String get serviceUnsupported => 'App 暂时不能使用这个功能';
  @override
  String get run => '执行';
  @override
  String runTitle(String name) => '执行“$name”？';
  @override
  String get serviceDone => '已完成';
  @override
  String get serviceUncertain => '没有收到结果，操作可能已经生效。请先核对实际情况，再决定要不要重试';
  @override
  String get serviceRefused => '$thing没能完成这个操作';
  @override
  String serviceRunning(String name) => '正在执行“$name”，最多等 10 秒';
  @override
  String rangeHint(String min, String max) => '$min 到 $max';
  @override
  String get fieldRequired => '请填写这一项';
  @override
  String get fieldInvalid => '请检查填写的内容';

  @override
  String get firmwareNone => '这台$thing暂时没有版本信息';
  @override
  String get firmwareLatest => '已是最新版本';
  @override
  String get firmwareAvailable => '有新版本。点“升级”后，$thing会自动下载安装，请保持联网和供电。';
  @override
  String get firmwareForced => '这是一个重要更新，$thing会自动安装，请保持联网和供电。';
  @override
  String get firmwarePending => '已安排升级。$thing下次启动时安装；想现在就装，把$thing关机再开机。';
  @override
  String get firmwareDownloading => '正在升级，请不要关机';
  @override
  String get firmwareSucceeded => '升级完成，正在等$thing报告新版本';
  @override
  String get firmwareFailed => '升级没有成功。请确认$thing已联网、供电正常，再试一次。';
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
  String get upgradeTitle => '升级$thing';
  @override
  String get upgradeMessage => '安装时请不要关机。';
  @override
  String get upgradeOffline => '$thing现在不在线，联网并启动后才会安装';
  @override
  String get firmwareOwnerUpgrades => '有新版本。只有$thing的主人可以升级。';
}

class DeviceStringsEn extends DeviceStrings {
  const DeviceStringsEn(super.words);

  /// Lowercase, for the middle of a sentence.
  String get thing => words.thing.toLowerCase();

  @override
  String get online => 'Online';
  @override
  String get offline => 'Offline';
  @override
  String get inactive => 'Not activated';
  @override
  String get disabled => 'Disabled';
  @override
  String lastSeen(String when) => 'Last heard from $when';

  @override
  String get detailTitle => 'Device';
  @override
  String get detailNotFound =>
      "This device doesn't exist or you don't have access to it";
  @override
  String battery(String percent) => 'Battery $percent';
  @override
  String get more => 'More';
  @override
  String get deviceInfo => 'Device information';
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
      'Only the person who added this $thing can rename it or acknowledge its '
      'alarms.';
  @override
  String get disabledNote =>
      "This $thing has been disabled, so it can't be adjusted. Contact support.";
  @override
  String get appliesLater => "Applies once it's online";
  @override
  String get waitingToConfirm => 'Waiting for the $thing';
  @override
  String get sending => 'Sending…';
  @override
  String get notApplied => "The $thing didn't apply the change";
  @override
  String failure(String code) => switch (code) {
    'link_not_encrypted' =>
      "The connection isn't encrypted, so nothing was sent",
    'unsupported' => "This $thing can't make that change",
    'invalid_arguments' || 'tool_failed' => 'The $thing refused the change',
    'mismatch' => 'The $thing shows a different value',
    'no_reply' || 'no_answer' || 'connection_lost' || 'platform_error' =>
      'No answer from the $thing; the change may not have happened',
    'expired' => 'The $thing stayed offline too long; the change was dropped',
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
  String get confirm => 'Confirm';
  @override
  String confirmWrite(String name, String value) => 'Set "$name" to $value?';
  @override
  String confirmWriteMessage(String device) =>
      'This changes what "$device" is doing.';

  @override
  String get advanced => 'Advanced';
  @override
  String get advancedNote =>
      'These functions have no name; they are mostly for troubleshooting.';
  @override
  String get readings => 'Readings';
  @override
  String get noReadings => 'No data yet';
  @override
  String readAt(String when) => 'read $when';
  @override
  String dataFrom(String when) => 'Updated $when';
  @override
  String get staleValues =>
      'The $thing is offline; these are the values from before.';
  @override
  String get uncertain => 'Doubtful value';
  @override
  String get activeAlarms => 'Active alarms';
  @override
  String get noActiveAlarms => 'No active alarms';
  @override
  String get allAlarms => 'Alarm history';
  @override
  String get trends => 'Trends';
  @override
  String get childDevices => 'Connected devices';
  @override
  String get noChildDevices => 'No connected devices yet';
  @override
  String childCount(int count) =>
      '${NumberFormat.decimalPattern('en').format(count)} connected';
  @override
  String address(String address) => 'Address $address';
  @override
  String get behindGateway =>
      'It is connected through a gateway and is added and removed with it.';

  @override
  String get nameField => '${words.thing} name';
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
  String unbindOwner(String name) =>
      'Remove "$name"? It leaves your account and has to be added again before '
      'you can see or control it.';
  @override
  String unbindMember(String name) =>
      'Remove "$name" from your account? The owner and others keep it.';
  @override
  String get unbindConfirm => 'Remove';
  @override
  String get unbound => '${words.thing} removed';

  @override
  String get noServices => 'This $thing has nothing you can run from here';
  @override
  String get servicesOffline =>
      'The $thing is offline. These work once it is online. Pull down to '
      'refresh.';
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
      'No result came back, but it may have happened. Check before trying '
      'again.';
  @override
  String get serviceRefused => "The $thing couldn't finish that";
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
  String get firmwareNone => 'No version information for this $thing yet';
  @override
  String get firmwareLatest => 'This is the latest version';
  @override
  String get firmwareAvailable =>
      'A new version is available. Tap Update and the $thing downloads and '
      'installs it. Keep it online and powered.';
  @override
  String get firmwareForced =>
      'This is an important update and the $thing installs it by itself. Keep '
      'it online and powered.';
  @override
  String get firmwarePending =>
      'Update scheduled. The $thing installs it when it next starts; to do it '
      'now, turn the $thing off and on again.';
  @override
  String get firmwareDownloading => "Updating. Don't turn the $thing off.";
  @override
  String get firmwareSucceeded =>
      'Updated. Waiting for the $thing to report its new version.';
  @override
  String get firmwareFailed =>
      "The update didn't finish. Check that the $thing is online and powered, "
      'then try again.';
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
  String get upgradeTitle => 'Update the $thing';
  @override
  String get upgradeMessage => "Don't turn it off while it installs.";
  @override
  String get upgradeOffline =>
      "The $thing is offline. It installs once it's online and started.";
  @override
  String get firmwareOwnerUpgrades =>
      "A new version is available. Only the $thing's owner can update it.";
}
