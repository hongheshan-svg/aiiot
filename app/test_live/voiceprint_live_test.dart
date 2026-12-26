// Voiceprints against a real server and a real speaker service, as the member
// pages use them. Run with tool/live_voiceprint.sh.

import 'dart:io';

import 'package:aiiot_app/app/modules.dart';
import 'package:aiiot_app/core/api/api.dart';
import 'package:aiiot_app/core/brand/brand_config.dart';
import 'package:aiiot_app/core/brand/brand_controller.dart';
import 'package:aiiot_app/core/config/app_config.dart';
import 'package:aiiot_app/core/preferences/app_preferences.dart';
import 'package:aiiot_app/core/recorder/recording.dart';
import 'package:aiiot_app/core/storage/key_value_store.dart';
import 'package:aiiot_app/features/auth/data/auth_service.dart';
import 'package:aiiot_app/features/devices/data/devices_repository_provider.dart';
import 'package:aiiot_app/modules/toy/members/data/members_repository_provider.dart';
import 'package:flutter/widgets.dart' show Color, Locale;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart' show ThemeMode;

import 'support.dart';

/// A recording of `<who><take>.wav` in the directory of the run.
Recording _take(String who, int take) => Recording(
  wav: File('${env('AIIOT_LIVE_RECORDINGS')}/$who$take.wav').readAsBytesSync(),
  length: const Duration(seconds: 5),
);

List<Recording> _takes(String who, [int from = 1]) => [
  for (var i = from; i < from + 3; i++) _take(who, i),
];

void main() {
  test('a member enrols, a toy is locked, and all of it is removed', () async {
    final app = ProviderContainer(
      overrides: [
        modulesOverride(),
        appConfigProvider.overrideWithValue(
          AppConfig(
            backend: Backend.http,
            apiBaseUrl: env('AIIOT_LIVE_BASE_URL'),
            appKey: env('AIIOT_LIVE_APP_KEY'),
          ),
        ),
        secureStoreProvider.overrideWithValue(MemoryKeyValueStore()),
        plainStoreProvider.overrideWithValue(MemoryKeyValueStore()),
        platformLocaleProvider.overrideWithValue(const Locale('zh', 'CN')),
        initialBrandProvider.overrideWithValue(
          const BrandConfig(
            name: 'live',
            primaryColor: Color(0xFF000000),
            themeMode: ThemeMode.light,
            features: {},
          ),
        ),
      ],
      retry: (_, _) => null,
    );
    addTearDown(() async {
      await Toy.stopAll();
      app.dispose();
    });

    await app.read(brandProvider.notifier).refresh();
    expect(app.read(brandProvider).has(BrandFeature.voiceprint), isTrue);
    await app
        .read(authServiceProvider)
        .registerWithEmail(
          email: 'voices@example.com',
          password: 'live-suite-password',
          nickname: 'Parent',
        );
    final members = app.read(membersRepositoryProvider);
    final devices = app.read(devicesRepositoryProvider);

    final toy = await Toy.start(
      product: env('AIIOT_LIVE_OPEN_PRODUCT'),
      mac: '02:00:00:00:00:03',
      turns: 0,
    );
    final device = await devices.bind(
      activationCode: await toy.activationCode(),
    );

    final mum = await members.create(name: '妈妈', role: MemberRole.adult);
    final dad = await members.create(name: '爸爸', role: MemberRole.adult);
    await expectLater(
      devices.update(device.id, voiceLock: VoiceLock.strict),
      throwsCode(ErrorCode.deviceVoiceLockRequiresVoiceprint),
    );
    // Two people in one set of recordings.
    await expectLater(
      members.enrol(
        mum.id,
        recordings: [_take('a', 1), _take('a', 2), _take('b', 1)],
        consent: true,
      ),
      throwsCode(ErrorCode.voiceprintSpeakerMismatch),
    );
    final enrolled = await members.enrol(
      mum.id,
      recordings: _takes('a'),
      consent: true,
    );
    expect(enrolled.voiceprint.state, VoiceprintState.enrolled);
    expect(enrolled.voiceprint.consentedAt, isNotNull);
    // The same person, from other recordings, under another name.
    await expectLater(
      members.enrol(dad.id, recordings: _takes('a', 2), consent: true),
      throwsCode(ErrorCode.voiceprintTooSimilar),
    );
    final other = await members.enrol(
      dad.id,
      recordings: _takes('b'),
      consent: true,
    );
    expect(other.voiceprint.state, VoiceprintState.enrolled);

    var detail = await devices.update(device.id, voiceLock: VoiceLock.strict);
    expect(detail.voiceLock, VoiceLock.strict);
    await members.deleteVoiceprint(mum.id);
    expect((await devices.get(device.id)).voiceLock, VoiceLock.strict);
    await members.delete(dad.id);
    detail = await devices.get(device.id);
    expect(detail.voiceLock, VoiceLock.off);
    final left = await members.list();
    expect(left.items.single.voiceprint.state, VoiceprintState.none);
  });
}
