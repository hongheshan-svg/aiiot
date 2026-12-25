import 'package:flutter/widgets.dart';

import '../../core/i18n/strings.dart';

abstract class AgentsStrings {
  const AgentsStrings();

  static const all = Strings<AgentsStrings>({
    'zh': _AgentsStringsZh(),
    'en': _AgentsStringsEn(),
  });

  static AgentsStrings of(BuildContext context) => all.of(context);

  String get title;
  String get listMessage;
  String get sampleAgent;
  String get create;
  String get formMessage;
  String get detail;
  String get detailMessage;
  String get edit;
  String get voices;
  String get voicesMessage;
}

class _AgentsStringsZh extends AgentsStrings {
  const _AgentsStringsZh();

  @override
  String get title => '角色';
  @override
  String get listMessage => '这里会列出官方角色和你创建的角色，给玩具换个性格。';
  @override
  String get sampleAgent => '示例：小小探险家';
  @override
  String get create => '创建角色';
  @override
  String get formMessage => '这里会填写名字、人设、开场白和声音。';
  @override
  String get detail => '角色详情';
  @override
  String get detailMessage => '这里会显示角色的介绍和声音，自建的角色可以编辑或删除。';
  @override
  String get edit => '编辑角色';
  @override
  String get voices => '选择声音';
  @override
  String get voicesMessage => '这里会列出可选的声音，可以先试听。';
}

class _AgentsStringsEn extends AgentsStrings {
  const _AgentsStringsEn();

  @override
  String get title => 'Characters';
  @override
  String get listMessage =>
      'Built-in characters and your own will be listed here, ready to give a toy a new personality.';
  @override
  String get sampleAgent => 'Example: 小小探险家';
  @override
  String get create => 'Create a character';
  @override
  String get formMessage =>
      'Name, personality, greeting and voice will be filled in here.';
  @override
  String get detail => 'Character';
  @override
  String get detailMessage =>
      'The description and voice will be shown here. Your own characters can be edited or deleted.';
  @override
  String get edit => 'Edit character';
  @override
  String get voices => 'Choose a voice';
  @override
  String get voicesMessage =>
      'Voices will be listed here, with samples to play.';
}
