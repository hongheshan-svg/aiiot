import 'package:flutter/widgets.dart';
import 'package:intl/intl.dart';

import '../../../core/i18n/strings.dart';

abstract class ChatsStrings {
  const ChatsStrings();

  static const all = Strings<ChatsStrings>({
    'zh': _ChatsStringsZh(),
    'en': _ChatsStringsEn(),
  });

  static ChatsStrings of(BuildContext context) => all.of(context);

  String get sessions;
  String get sessionsNote;
  String get noSessions;
  String get deviceNotFound;
  String minutes(int count);
  String get ongoing;
  String get messages;
  String get child;
  String get speaker;
  String get toy;
  String get noText;
  String get sessionGone;
  String get delete;
  String get deleteTitle;
  String get deleteMessage;
  String get deleted;
}

class _ChatsStringsZh extends ChatsStrings {
  const _ChatsStringsZh();

  static String _number(int value) =>
      NumberFormat.decimalPattern('zh').format(value);

  @override
  String get sessions => '聊天记录';
  @override
  String get sessionsNote => '聊天记录只有绑定玩具的家长能看。';
  @override
  String get noSessions => '还没有聊天记录';
  @override
  String get deviceNotFound => '设备不存在或无权访问';
  @override
  String minutes(int count) => '${_number(count)} 分钟';
  @override
  String get ongoing => '进行中';
  @override
  String get messages => '对话详情';
  @override
  String get child => '孩子';
  @override
  String get speaker => '说话人';
  @override
  String get toy => '玩具 · AI 生成';
  @override
  String get noText => '这段对话没有保存文字';
  @override
  String get sessionGone => '这段对话已经不在了';
  @override
  String get delete => '删除这段对话';
  @override
  String get deleteTitle => '删除这段对话？';
  @override
  String get deleteMessage => '删除后不能恢复。';
  @override
  String get deleted => '已删除';
}

class _ChatsStringsEn extends ChatsStrings {
  const _ChatsStringsEn();

  static String _number(int value) =>
      NumberFormat.decimalPattern('en').format(value);

  @override
  String get sessions => 'Conversations';
  @override
  String get sessionsNote =>
      'Only the parent who added the toy can read these conversations.';
  @override
  String get noSessions => 'No conversations yet';
  @override
  String get deviceNotFound =>
      "This device doesn't exist or you don't have access to it";
  @override
  String minutes(int count) => '${_number(count)} min';
  @override
  String get ongoing => 'Ongoing';
  @override
  String get messages => 'Conversation';
  @override
  String get child => 'Child';
  @override
  String get speaker => 'Speaker';
  @override
  String get toy => 'Toy · AI generated';
  @override
  String get noText => 'No text was saved for this conversation';
  @override
  String get sessionGone => 'This conversation is gone';
  @override
  String get delete => 'Delete this conversation';
  @override
  String get deleteTitle => 'Delete this conversation?';
  @override
  String get deleteMessage => "This can't be undone.";
  @override
  String get deleted => 'Deleted';
}
