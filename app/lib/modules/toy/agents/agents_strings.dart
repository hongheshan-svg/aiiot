import 'package:flutter/widgets.dart';

import '../../../core/i18n/strings.dart';

abstract class AgentsStrings {
  const AgentsStrings();

  static const all = Strings<AgentsStrings>({
    'zh': _AgentsStringsZh(),
    'en': _AgentsStringsEn(),
  });

  static AgentsStrings of(BuildContext context) => all.of(context);

  String get title;
  String get endsConversation;
  String get templates;
  String get mine;
  String get noTemplates;
  String get noMine;
  String get create;
  String get copy;
  String get edit;
  String get editTitle;
  String get currentDetail;
  String get saved;
  String get ownerOnly;
  String get detail;
  String get use;
  String get inUse;
  String get editAction;
  String get name;
  String get nameHint;
  String get description;
  String get descriptionHint;
  String get persona;
  String get personaHint;
  String get greeting;
  String get greetingHint;
  String get language;
  String get followsToy;
  String get voice;
  String get memory;
  String get memoryHelp;
  String get memoryOn;
  String get memoryOff;
  String get nameRequired;
  String get personaRequired;
  String get templatePersona;
  String get myVoice;
  String get voiceTraining;
  String get voiceFailed;
  String get manageVoices;
  String get voiceGone;
  String get voiceReset;
  String get defaultVoice;
  String get unavailableVoice;
  String get delete;
  String get deleteTitle;
  String get deleteMessage;
  String get deleted;
  String get discardTitle;
  String get discardMessage;
  String get discard;
  String get chooseVoice;
  String get allLanguages;
  String get noVoices;
  String get showAll;
  String get noSample;
  String get play;
  String get stop;
  String get cannotPlay;
  String get female;
  String get male;
  String get child;
  String get neutral;

  /// The name of a copy of a built-in character.
  String copyName(String name);
}

class _AgentsStringsZh extends AgentsStrings {
  const _AgentsStringsZh();

  @override
  String get title => '角色与声音';
  @override
  String get endsConversation => '更换角色或声音会结束正在进行的对话。';
  @override
  String get templates => '角色';
  @override
  String get mine => '我的角色';
  @override
  String get noTemplates => '还没有可选的角色';
  @override
  String get noMine => '还没有自建角色';
  @override
  String get create => '新建角色';
  @override
  String get copy => '复制并修改';
  @override
  String get edit => '编辑';
  @override
  String get editTitle => '编辑角色';
  @override
  String get currentDetail => '当前角色详情';
  @override
  String get saved => '保存成功';
  @override
  String get ownerOnly => '只有玩具的主人可以更换角色。';
  @override
  String get detail => '角色详情';
  @override
  String get use => '让玩具扮演这个角色';
  @override
  String get inUse => '玩具正在扮演这个角色';
  @override
  String get editAction => '编辑角色';
  @override
  String get name => '名称';
  @override
  String get nameHint => '例如：故事熊';
  @override
  String get description => '简介';
  @override
  String get descriptionHint => '一句话介绍这个角色';
  @override
  String get persona => '人设';
  @override
  String get personaHint => '它是谁，怎么和孩子说话';
  @override
  String get greeting => '开场白';
  @override
  String get greetingHint => '对话开始时说的第一句话';
  @override
  String get language => '语言';
  @override
  String get followsToy => '跟随设备';
  @override
  String get voice => '声音';
  @override
  String get memory => '记忆';
  @override
  String get memoryHelp => '记住以前聊过的内容';
  @override
  String get memoryOn => '开启';
  @override
  String get memoryOff => '关闭';
  @override
  String get nameRequired => '请填写名称';
  @override
  String get personaRequired => '请填写人设';
  @override
  String get templatePersona => '官方角色的人设不能复制，请自己写一段。';
  @override
  String get voiceGone => '原来的声音现在不可用，请重新选择';
  @override
  String get myVoice => '我的声音';
  @override
  String get voiceTraining => '正在制作';
  @override
  String get voiceFailed => '制作失败';
  @override
  String get manageVoices => '录制和管理我的声音';
  @override
  String get voiceReset => '语言换了，声音已改回默认声音';
  @override
  String get defaultVoice => '默认声音';
  @override
  String get unavailableVoice => '不可用';
  @override
  String get delete => '删除角色';
  @override
  String get deleteTitle => '删除这个角色？';
  @override
  String get deleteMessage => '正在使用它的玩具会换回默认角色。删除后无法恢复。';
  @override
  String get deleted => '已删除';
  @override
  String get discardTitle => '放弃修改？';
  @override
  String get discardMessage => '刚才的修改还没有保存。';
  @override
  String get discard => '放弃';
  @override
  String get chooseVoice => '选择声音';
  @override
  String get allLanguages => '全部语言';
  @override
  String get noVoices => '这种语言还没有可选的声音';
  @override
  String get showAll => '查看全部语言';
  @override
  String get noSample => '暂无试听';
  @override
  String get play => '试听';
  @override
  String get stop => '停止试听';
  @override
  String get cannotPlay => '暂时无法播放';
  @override
  String get female => '女声';
  @override
  String get male => '男声';
  @override
  String get child => '童声';
  @override
  String get neutral => '中性';
  @override
  String copyName(String name) => '$name（我的）';
}

class _AgentsStringsEn extends AgentsStrings {
  const _AgentsStringsEn();

  @override
  String get title => 'Characters and voices';
  @override
  String get endsConversation =>
      'Changing the character or voice ends the current conversation.';
  @override
  String get templates => 'Characters';
  @override
  String get mine => 'My characters';
  @override
  String get noTemplates => 'No characters to choose from yet';
  @override
  String get noMine => 'You have not created a character yet';
  @override
  String get create => 'New character';
  @override
  String get copy => 'Customize';
  @override
  String get edit => 'Edit';
  @override
  String get editTitle => 'Edit character';
  @override
  String get currentDetail => 'Current one';
  @override
  String get saved => 'Saved';
  @override
  String get ownerOnly => "Only the toy's owner can change its character.";
  @override
  String get detail => 'Character';
  @override
  String get use => 'Use for this toy';
  @override
  String get inUse => 'The toy is playing this character';
  @override
  String get editAction => 'Edit character';
  @override
  String get name => 'Name';
  @override
  String get nameHint => 'For example: Story Bear';
  @override
  String get description => 'Summary';
  @override
  String get descriptionHint => 'One line about this character';
  @override
  String get persona => 'Personality';
  @override
  String get personaHint => 'Who it is and how it talks with your child';
  @override
  String get greeting => 'Greeting';
  @override
  String get greetingHint => 'The first thing it says';
  @override
  String get language => 'Language';
  @override
  String get followsToy => 'Follows the toy';
  @override
  String get voice => 'Voice';
  @override
  String get memory => 'Memory';
  @override
  String get memoryHelp => 'Remembers earlier conversations';
  @override
  String get memoryOn => 'On';
  @override
  String get memoryOff => 'Off';
  @override
  String get nameRequired => 'Enter a name';
  @override
  String get personaRequired => 'Describe the personality';
  @override
  String get templatePersona =>
      "A built-in character's personality can't be copied. Write your own.";
  @override
  String get voiceGone =>
      "The previous voice isn't available now. Choose another.";
  @override
  String get myVoice => 'My voice';
  @override
  String get voiceTraining => 'Being made';
  @override
  String get voiceFailed => "Couldn't be made";
  @override
  String get manageVoices => 'Record and manage my voices';
  @override
  String get voiceReset =>
      'The voice was reset to the default for the new language';
  @override
  String get defaultVoice => 'Default voice';
  @override
  String get unavailableVoice => 'Unavailable';
  @override
  String get delete => 'Delete character';
  @override
  String get deleteTitle => 'Delete this character?';
  @override
  String get deleteMessage =>
      'Toys using it go back to their default character. This cannot be undone.';
  @override
  String get deleted => 'Deleted';
  @override
  String get discardTitle => 'Discard changes?';
  @override
  String get discardMessage => 'Your changes have not been saved.';
  @override
  String get discard => 'Discard';
  @override
  String get chooseVoice => 'Choose a voice';
  @override
  String get allLanguages => 'All languages';
  @override
  String get noVoices => 'No voices for this language yet';
  @override
  String get showAll => 'Show all languages';
  @override
  String get noSample => 'No sample';
  @override
  String get play => 'Play sample';
  @override
  String get stop => 'Stop';
  @override
  String get cannotPlay => "Can't play this right now";
  @override
  String get female => 'Female';
  @override
  String get male => 'Male';
  @override
  String get child => 'Child';
  @override
  String get neutral => 'Neutral';
  @override
  String copyName(String name) => 'My $name';
}
