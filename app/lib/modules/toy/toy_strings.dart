// The words of the toy module.

import 'package:flutter/widgets.dart';

import '../../core/api/api.dart';
import '../../core/i18n/strings.dart';
import '../../core/modules/device_strings.dart';

/// Texts only toys have.
abstract class ToyStrings {
  const ToyStrings();

  static const all = Strings<ToyStrings>({'zh': _ToyZh(), 'en': _ToyEn()});

  static ToyStrings of(BuildContext context) => all.of(context);

  String get character;
  String get conversations;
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
  String enrolledCount(String count);
  String get addTitle;
  String get bindTitle;
  String get turnOnTitle;
  String get turnOnHelp;
  String get newToy;
  String get newToyHelp;
  String get usedToy;
  String get usedToyHelp;
  String get alreadyOnline;
  String get guideTitle;
  String get guideHelp;
  List<String> guideSteps(String hotspotPrefix, String portalAddress);
  String get guideNote;
  String get bindHelp;
  String get activationCode;
  String get nameLabel;
  String get codeShort;
  String get codeInvalid;
  String get codeExpired;
  String get alreadyBound;
  String bindDevHint(String codes, String expired, String bound);
  String boundTitle(String name);
  String get boundMessage;
  String get leaveMessage;
  String get saved;
  String get ownerOnlyNote;
  String get aiNotice;
  String get guideEntry;
  String get guideEntryHelp;
  String get myVoices;
  String voiceCount(String count);
  String memberCount(String count);
  String get voiceData;
}

class _ToyZh extends ToyStrings {
  const _ToyZh();

  @override
  String get character => '角色与声音';
  @override
  String get conversations => '聊天记录';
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
  String get bindHelp => '打开玩具并连上网络，它会念出 6 位激活码。只有绑定的人能看聊天记录和改设置。';
  @override
  String get activationCode => '6 位激活码';
  @override
  String get nameLabel => '玩具名称（可不填）';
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
  String get leaveMessage => '玩具还没有设置好，下次要从头开始。';
  @override
  String get saved => '保存成功';
  @override
  String get ownerOnlyNote => '只有绑定玩具的家长能改名字和换角色。';
  @override
  String get aiNotice => 'AI 玩具 · 回答由人工智能生成';
  @override
  String get guideEntry => '添加 AI 玩具';
  @override
  String get guideEntryHelp => '打开玩具，按步骤连上 WiFi';
  @override
  String get myVoices => '我的声音';
  @override
  String voiceCount(String count) => '$count 个';
  @override
  String memberCount(String count) => '$count 人';
  @override
  String get voiceData => '你录制的声音、家庭成员资料和声纹会一起删除';
}

class _ToyEn extends ToyStrings {
  const _ToyEn();

  @override
  String get character => 'Character and voice';
  @override
  String get conversations => 'Conversations';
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
  String get bindHelp =>
      'Turn the toy on and connect it; it reads out a 6-digit code. Only the '
      'person who adds it can read its conversations and change its settings.';
  @override
  String get activationCode => '6-digit activation code';
  @override
  String get nameLabel => 'Toy name (optional)';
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
  String get leaveMessage =>
      "The toy isn't set up yet; you will have to start over.";
  @override
  String get saved => 'Saved';
  @override
  String get ownerOnlyNote =>
      'Only the parent who added this toy can rename it or change its '
      'character.';
  @override
  String get aiNotice => 'AI toy · Answers are generated by AI';
  @override
  String get guideEntry => 'Add an AI toy';
  @override
  String get guideEntryHelp => 'Turn the toy on and get it onto Wi-Fi';
  @override
  String get myVoices => 'My voices';
  @override
  String voiceCount(String count) => count;
  @override
  String memberCount(String count) => count;
  @override
  String get voiceData =>
      'The voices you recorded, your family members and their voiceprints are '
      'deleted too';
}

/// The words of the device pages where a toy says it its own way.
class ToyDeviceStringsZh extends DeviceStringsZh {
  const ToyDeviceStringsZh(super.words);

  @override
  String get appliesLater => '下次说话时生效';
  @override
  String get unbind => '解绑玩具';
  @override
  String unbindOwner(String name) =>
      '确定解绑“$name”吗？这台玩具的聊天记录和设置会一起删除，不能恢复；玩具要重新添加才能使用。';
  @override
  String get unbindConfirm => '解绑';
  @override
  String get unbound => '已解绑';
  @override
  String get servicesOffline => '玩具现在不在线，唤醒它之后才能使用这些功能。下拉可以刷新。';
  @override
  String get serviceUncertain => '没有收到结果，操作可能已经生效。请看一下玩具，再决定要不要重试';
  @override
  String get firmwareAvailable => '有新版本。点“升级”后，玩具会自动下载安装，请保持联网和电量充足。';
  @override
  String get firmwareForced => '这是一个重要更新，玩具会自动安装，请保持联网和电量充足。';
  @override
  String get firmwareFailed => '升级没有成功。请确认玩具已联网、电量充足，再试一次。';
  @override
  String get ownerOnly => '只有绑定玩具的家长能改名字和换角色。';

  @override
  String? errorText(ApiException error) =>
      error.matches(ErrorCode.deviceServiceFailed) &&
          (error.detail?.endsWith('(link_not_encrypted)') ?? false)
      ? '玩具的连接没有加密，所以控制功能已关闭'
      : null;
}

class ToyDeviceStringsEn extends DeviceStringsEn {
  const ToyDeviceStringsEn(super.words);

  @override
  String get appliesLater => 'Applies next time it talks';
  @override
  String get unbind => 'Remove this toy';
  @override
  String unbindOwner(String name) =>
      'Remove "$name"? Its chat history and settings are deleted and cannot be '
      'restored. The toy has to be added again before it can be used.';
  @override
  String get unbindConfirm => 'Remove';
  @override
  String get servicesOffline =>
      'The toy is offline. Wake it up to use these. Pull down to refresh.';
  @override
  String get serviceUncertain =>
      'No result came back, but it may have happened. Check the toy before '
      'trying again.';
  @override
  String get firmwareAvailable =>
      'A new version is available. Tap Update and the toy downloads and installs it. Keep it online and charged.';
  @override
  String get firmwareForced =>
      'This is an important update and the toy installs it by itself. Keep it '
      'online and charged.';
  @override
  String get firmwareFailed =>
      "The update didn't finish. Check that the toy is online and charged, then try again.";
  @override
  String get ownerOnly =>
      'Only the parent who added this toy can rename it or change its '
      'character.';

  @override
  String? errorText(ApiException error) =>
      error.matches(ErrorCode.deviceServiceFailed) &&
          (error.detail?.endsWith('(link_not_encrypted)') ?? false)
      ? "The connection to the toy isn't encrypted, so control is "
            'switched off.'
      : null;
}
