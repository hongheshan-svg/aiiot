// Voice cloning, end to end but for the speech vendor. Run with
// tool/live_voice.sh. The whole app runs headless against the real server: its
// pages record a generated sound, follow the training, and delete the voice.

import 'dart:async';
import 'dart:io';
import 'dart:math' as math;
import 'dart:typed_data';

import 'package:aiiot_app/app/app.dart';
import 'package:aiiot_app/app/modules.dart';
import 'package:aiiot_app/app/router.dart';
import 'package:aiiot_app/core/api/api.dart';
import 'package:aiiot_app/core/brand/brand_config.dart';
import 'package:aiiot_app/core/brand/brand_controller.dart';
import 'package:aiiot_app/core/config/app_config.dart';
import 'package:aiiot_app/core/consent/consent_store.dart';
import 'package:aiiot_app/core/preferences/app_preferences.dart';
import 'package:aiiot_app/core/push/push_gateway.dart';
import 'package:aiiot_app/core/push/time_zones.dart';
import 'package:aiiot_app/core/recorder/recorder_engine.dart';
import 'package:aiiot_app/core/recorder/recording.dart';
import 'package:aiiot_app/core/storage/key_value_store.dart';
import 'package:aiiot_app/core/widgets/controls.dart';
import 'package:aiiot_app/features/auth/data/auth_service.dart';
import 'package:aiiot_app/modules/toy/agents/data/agents_repository_provider.dart';
import 'package:aiiot_app/modules/toy/toy_paths.dart';
import 'package:aiiot_app/modules/toy/voices/data/voices_repository_provider.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import '../test/support/actions.dart';
import '../test/support/recorder.dart';
import 'support.dart';

class _Zones implements TimeZones {
  @override
  Future<String> current() async => 'Asia/Shanghai';

  @override
  Future<List<String>> all() async => const ['Asia/Shanghai'];
}

/// A microphone that hears bursts of a tone with pauses between them, as speech
/// has: the server refuses a sound without any.
class _Microphone extends FakeMicrophone {
  StreamController<Uint8List>? _sound;

  @override
  Future<Stream<Uint8List>> start(int sampleRate) async {
    await super.start(sampleRate);
    return (_sound = StreamController()).stream;
  }

  @override
  void speak(Duration length) {
    final samples = recordingSampleRate * length.inMilliseconds ~/ 1000;
    final data = ByteData(samples * 2);
    for (var i = 0; i < samples; i++) {
      final pause = i ~/ (recordingSampleRate ~/ 2) % 3 == 2;
      final value = pause ? 0 : (8000 * math.sin(i * 0.2)).round();
      data.setInt16(i * 2, value, Endian.little);
    }
    _sound!.add(data.buffer.asUint8List());
  }

  @override
  Future<void> stop() async {
    unawaited(_sound?.close());
    _sound = null;
    await super.stop();
  }
}

void main() {
  // Real time and a real network.
  LiveTestWidgetsFlutterBinding.ensureInitialized().framePolicy =
      LiveTestWidgetsFlutterBindingFramePolicy.fullyLive;

  testWidgets('a voice is recorded, trained, chosen and deleted', (
    tester,
  ) async {
    // The test binding answers every request itself; this one is to get out.
    HttpOverrides.global = null;
    const brand = BrandConfig(
      name: 'live',
      primaryColor: Color(0xFF1F7A6C),
      themeMode: ThemeMode.light,
      features: {BrandFeature.emailLogin},
    );
    final microphone = _Microphone();
    final kit = RecordingKit();
    final plain = MemoryKeyValueStore();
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
        ...kit.overrides.skip(1),
        pushGatewayProvider.overrideWithValue(
          FakePushGateway(permission: PushPermission.denied),
        ),
        timeZonesProvider.overrideWithValue(_Zones()),
        recorderEngineProvider.overrideWithValue(() => microphone),
        secureStoreProvider.overrideWithValue(MemoryKeyValueStore()),
        plainStoreProvider.overrideWithValue(plain),
        consentStoreProvider.overrideWith(
          (ref) => ConsentStore(plain, accepted: termsVersionOf(brand)),
        ),
        platformLocaleProvider.overrideWithValue(const Locale('zh', 'CN')),
        initialBrandProvider.overrideWithValue(brand),
      ],
      retry: (_, _) => null,
    );
    addTearDown(app.dispose);

    Future<void> until(String what, FutureOr<bool> Function() done) async {
      final end = DateTime.now().add(const Duration(seconds: 30));
      while (!await done()) {
        if (DateTime.now().isAfter(end)) {
          final shown = find
              .byType(Text)
              .evaluate()
              .map((e) => (e.widget as Text).data);
          fail('Timed out waiting for $what; on screen: ${shown.toList()}');
        }
        await tester.pump(const Duration(milliseconds: 200));
      }
    }

    Future<void> press(Finder finder) async {
      await until('$finder', () => finder.evaluate().isNotEmpty);
      await tester.pump(const Duration(milliseconds: 300));
      await tester.ensureVisible(finder);
      await tester.pump(const Duration(milliseconds: 300));
      await tester.tap(finder);
      await tester.pump(const Duration(milliseconds: 300));
    }

    Future<int> count(String query) async {
      final result = await Process.run('sqlite3', [
        '${env('AIIOT_LIVE_DIR')}/data/aiiot.db',
        query,
      ]);
      expect(result.exitCode, 0, reason: '${result.stderr}');
      return int.parse('${result.stdout}'.trim());
    }

    await tester.pumpWidget(
      UncontrolledProviderScope(container: app, child: const AiiotApp()),
    );
    await app
        .read(authServiceProvider)
        .registerWithEmail(
          email: 'voice@example.com',
          password: 'live-suite-password',
          nickname: 'Parent',
        );
    await app.read(brandProvider.notifier).refresh();
    expect(app.read(brandProvider).has(BrandFeature.voiceClone), isTrue);
    expect(app.read(brandProvider).voiceCloneLimit, 3);
    // The server's terms, which the router asks to be accepted.
    await app
        .read(consentStoreProvider)
        .accept(termsVersionOf(app.read(brandProvider)));
    await tester.pump(const Duration(seconds: 1));

    // The list first: the record page goes back to it.
    unawaited(app.read(routerProvider).push(ToyPaths.voices));
    await press(button('录制我的声音'));
    await press(find.byType(RoundCheck));
    await press(button('下一步'));
    await press(button('开始录音'));
    await until('the microphone', () => microphone.recording);
    microphone.speak(const Duration(seconds: 12));
    await tester.pump(const Duration(seconds: 1));
    await press(button('读完了'));
    await press(button('上传并制作'));

    final voices = app.read(voicesRepositoryProvider);
    await until(
      'the voice in the list',
      () async => (await voices.mine()).items.isNotEmpty,
    );
    final made = (await voices.mine()).items.single;
    expect(made.status, VoiceStatus.training);
    expect(made.consentedAt, isNotNull);
    await until('the list to show it ready', () {
      return find.text('可以使用').evaluate().isNotEmpty;
    });
    final ready = await voices.get(made.id);
    expect(ready.status, VoiceStatus.ready);

    // The sample is served to the owner.
    final client = HttpClient();
    final response = await (await client.getUrl(Uri.parse(ready.sampleUrl!)))
        .close();
    expect(response.statusCode, 200);
    final sample = await response.fold<int>(0, (n, part) => n + part.length);
    expect(sample, greaterThan(44));
    client.close();
    expect(
      await count(
        "select count(*) from voices where recording_key <> '' and kind = 'cloned'",
      ),
      0,
      reason: 'the recording goes once the voice is ready',
    );

    final agents = app.read(agentsRepositoryProvider);
    final agent = await agents.create(
      const AgentCreate(name: 'Bedtime', personaPrompt: 'Tell stories.'),
    );
    final chosen = await agents.update(agent.id, AgentUpdate(voiceId: made.id));
    expect(chosen.voiceId, made.id);

    await press(link('删除').first);
    await press(confirm('删除'));
    await until(
      'the voice to be gone',
      () async => (await voices.mine()).items.isEmpty,
    );
    expect((await agents.get(agent.id)).voiceId, isNull);
    expect(await count("select count(*) from voices where kind = 'cloned'"), 0);
    // The demo vendor takes voices into no bought slots: the row goes with it.
    await until(
      'the vendor to be told',
      () async => await count('select count(*) from voice_slots') == 0,
    );

    await app.read(authServiceProvider).signOut();
    await tester.pump(const Duration(seconds: 5));
  });
}
