import 'package:flutter/widgets.dart';

import '../../core/i18n/strings.dart';

abstract class ChatsStrings {
  const ChatsStrings();

  static const all = Strings<ChatsStrings>({
    'zh': _ChatsStringsZh(),
    'en': _ChatsStringsEn(),
  });

  static ChatsStrings of(BuildContext context) => all.of(context);

  String get sessions;
  String get sessionsMessage;
  String get sampleSession;
  String get messages;
  String get messagesMessage;
}

class _ChatsStringsZh extends ChatsStrings {
  const _ChatsStringsZh();

  @override
  String get sessions => '对话记录';
  @override
  String get sessionsMessage => '这里会按时间列出玩具和孩子的每段对话。';
  @override
  String get sampleSession => '示例：聊恐龙';
  @override
  String get messages => '对话内容';
  @override
  String get messagesMessage => '这里会显示说过的话，有录音的可以播放。';
}

class _ChatsStringsEn extends ChatsStrings {
  const _ChatsStringsEn();

  @override
  String get sessions => 'Conversations';
  @override
  String get sessionsMessage =>
      'Each conversation between the toy and your child will be listed here by time.';
  @override
  String get sampleSession => 'Example: about dinosaurs';
  @override
  String get messages => 'Conversation';
  @override
  String get messagesMessage =>
      'What was said will be shown here, with recordings to play.';
}
