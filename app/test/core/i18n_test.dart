import 'dart:io';

import 'package:aiiot_app/core/avatar/avatar_strings.dart';
import 'package:aiiot_app/core/i18n/core_strings.dart';
import 'package:aiiot_app/core/i18n/formats.dart';
import 'package:aiiot_app/core/i18n/locales.dart';
import 'package:aiiot_app/core/i18n/strings.dart';
import 'package:aiiot_app/core/recorder/recorder_strings.dart';
import 'package:aiiot_app/features/alarms/alarms_strings.dart';
import 'package:aiiot_app/features/auth/auth_strings.dart';
import 'package:aiiot_app/features/auth/presentation/auth_widgets.dart';
import 'package:aiiot_app/features/consent/consent_strings.dart';
import 'package:aiiot_app/features/devices/devices_strings.dart';
import 'package:aiiot_app/features/profile/profile_strings.dart';
import 'package:aiiot_app/features/push/push_strings.dart';
import 'package:aiiot_app/modules/photo_learning/photo_learning_strings.dart';
import 'package:aiiot_app/modules/toy/agents/agents_strings.dart';
import 'package:aiiot_app/modules/toy/chats/chats_strings.dart';
import 'package:aiiot_app/modules/toy/members/members_strings.dart';
import 'package:aiiot_app/modules/toy/toy_strings.dart';
import 'package:aiiot_app/modules/toy/voices/voices_strings.dart';
import 'package:aiiot_app/modules/toy/wake/wake_strings.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:intl/date_symbol_data_local.dart';

const _all = <Strings<Object>>[
  CoreStrings.all,
  AvatarStrings.all,
  AgentsStrings.all,
  AuthStrings.all,
  ChatsStrings.all,
  ConsentStrings.all,
  DevicesStrings.all,
  ProfileStrings.all,
  RecorderStrings.all,
  MembersStrings.all,
  VoicesStrings.all,
  AlarmsStrings.all,
  PushStrings.all,
  ToyStrings.all,
  WakeStrings.all,
  PhotoLearningStrings.all,
];

void main() {
  test('every set of texts has every language', () {
    final declared = Directory('lib')
        .listSync(recursive: true)
        .whereType<File>()
        .where(
          (file) =>
              file.path.endsWith('_strings.dart') &&
              // Words around a product's name: one class per language, which
              // the compiler holds to be complete.
              !file.path.endsWith('device_strings.dart'),
        );
    expect(_all, hasLength(declared.length), reason: 'list new ones here');
    final codes = {for (final language in appLocales) language.code};
    for (final strings in _all) {
      expect(strings.byLanguage.keys.toSet(), codes, reason: '$strings');
    }
  });

  test('dates, times and numbers follow the language', () async {
    await initializeDateFormatting();
    final time = DateTime(2026, 12, 25, 9, 5);
    final now = DateTime(2026, 12, 26);
    expect(AppFormats('zh_CN').day(time), '12月25日星期五');
    expect(AppFormats('en').day(time), 'Friday, December 25');
    expect(AppFormats('en').dateTime(time, now: now), 'Dec 25 09:05');
    expect(
      AppFormats('en').dateTime(time, now: DateTime(2027)),
      'Dec 25, 2026 09:05',
    );
    expect(AppFormats('en').number(12345), '12,345');
  });

  test('phone numbers become E.164 for the chosen calling code', () {
    expect(normalizePhone('138 0013-8000'), '+8613800138000');
    expect(normalizePhone('+86 138 0013 8000'), '+8613800138000');
    expect(normalizePhone('12800138000'), isNull);
    expect(normalizePhone('+8612800138000'), isNull);
    expect(normalizePhone('(415) 555.0100', code: '+1'), '+14155550100');
    expect(normalizePhone('91234567', code: '+852'), '+85291234567');
    expect(normalizePhone('07700900000', code: '+44'), isNull);
    expect(normalizePhone('+44 7700 900000', code: '+1'), '+447700900000');
    expect(normalizePhone('123', code: '+1'), isNull);
    expect(normalizePhone('12345678901234', code: '+852'), isNull);
  });
}
