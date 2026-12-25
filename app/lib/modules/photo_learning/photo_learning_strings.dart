import 'package:flutter/widgets.dart';

import '../../core/i18n/strings.dart';

abstract class PhotoLearningStrings {
  const PhotoLearningStrings();

  static const all = Strings<PhotoLearningStrings>({'zh': _Zh(), 'en': _En()});

  static PhotoLearningStrings of(BuildContext context) => all.of(context);

  String get collection;
  String get learningRecord;
  String get demoData;
  String get emptyCollection;
  String get emptyRecord;
  String seen(int times, String since);
  String day(int photos, int newThings, int minutes);
}

class _Zh extends PhotoLearningStrings {
  const _Zh();

  @override
  String get collection => '认识的东西';
  @override
  String get learningRecord => '学习记录';
  @override
  String get demoData => '演示数据：识物学习机的服务端还没有建好，这里的内容是编出来的。';
  @override
  String get emptyCollection => '还没有认识任何东西';
  @override
  String get emptyRecord => '还没有学习记录';
  @override
  String seen(int times, String since) => '认出 $times 次 · $since第一次';
  @override
  String day(int photos, int newThings, int minutes) =>
      '拍了 $photos 次，认识了 $newThings 样新东西，用了 $minutes 分钟';
}

class _En extends PhotoLearningStrings {
  const _En();

  @override
  String get collection => 'Things it knows';
  @override
  String get learningRecord => 'Learning record';
  @override
  String get demoData =>
      'Sample data: the learning camera has no server yet, so what you see '
      'here is made up.';
  @override
  String get emptyCollection => 'Nothing recognised yet';
  @override
  String get emptyRecord => 'No learning record yet';
  @override
  String seen(int times, String since) =>
      'Recognised ${times == 1 ? 'once' : '$times times'} · first $since';
  @override
  String day(int photos, int newThings, int minutes) =>
      '$photos ${photos == 1 ? 'photo' : 'photos'}, '
      '$newThings new ${newThings == 1 ? 'thing' : 'things'}, '
      '$minutes ${minutes == 1 ? 'minute' : 'minutes'}';
}
