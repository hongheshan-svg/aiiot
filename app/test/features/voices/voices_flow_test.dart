import 'dart:async';

import 'package:aiiot_app/core/api/api.dart';
import 'package:aiiot_app/core/brand/brand_config.dart';
import 'package:aiiot_app/core/fake/fake_backend.dart';
import 'package:aiiot_app/core/fake/fake_seed.dart';
import 'package:aiiot_app/core/routing/app_paths.dart';
import 'package:aiiot_app/core/widgets/app_scaffold.dart';
import 'package:aiiot_app/core/widgets/cards.dart';
import 'package:aiiot_app/core/widgets/controls.dart';
import 'package:aiiot_app/modules/toy/toy_paths.dart';
import 'package:aiiot_app/modules/toy/voices/presentation/voices_page.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import '../../support/actions.dart';
import '../../support/harness.dart';
import '../../support/recorder.dart';

void main() {
  late Harness app;
  late RecordingKit kit;

  FakeAccount account() => app.backend.accounts.values.first;

  Future<void> open(
    WidgetTester tester, {
    String at = ToyPaths.voices,
    BrandConfig? brand,
    Locale locale = const Locale('zh', 'CN'),
    void Function()? before,
  }) async {
    kit = RecordingKit();
    app = Harness(
      locale: locale,
      brand: brand ?? voiceBrand(),
      overrides: kit.overrides,
    );
    await app.signIn();
    before?.call();
    await app.pumpApp(tester, at: at);
  }

  /// From the list to the passage being read.
  Future<void> toReading(WidgetTester tester) async {
    await tap(tester, button('录制我的声音'));
    await tap(tester, find.byType(RoundCheck));
    await tap(tester, button('下一步'));
    await tap(tester, button('开始录音'));
  }

  Future<void> toTaken(WidgetTester tester) async {
    await toReading(tester);
    await kit.speak(tester, 12);
    await tap(tester, button('读完了'));
  }

  group('list', () {
    testWidgets('shows states, the reason and what is left', (tester) async {
      await open(tester);
      expect(find.text('妈妈的声音'), findsOneWidget);
      expect(find.text('可以使用'), findsOneWidget);
      expect(find.textContaining('这段录音学不出声音'), findsOneWidget);
      // The failed one takes no place.
      expect(find.text('还可以录制 2 个（最多 3 个）'), findsOneWidget);
      expect(button('录制我的声音'), findsOneWidget);
    });

    testWidgets('plays the sample of a ready voice only', (tester) async {
      await open(tester);
      expect(find.bySemanticsLabel('试听 爸爸的声音'), findsNothing);
      await tester.tap(find.byTooltip('试听 妈妈的声音'));
      await tester.pump();
      expect(kit.player.loaded, hasLength(1));
      kit.player.finish();
      await tester.pumpAndSettle();
    });

    testWidgets('deletes and frees the voice of characters', (tester) async {
      await open(
        tester,
        before: () {
          final agent = account().agents.first;
          account().agents[0] = agent.copyWith(voiceId: FakeSeed.momVoiceId);
        },
      );
      await tap(tester, link('删除').first);
      expect(find.text('删除“妈妈的声音”？'), findsOneWidget);
      expect(
        find.text('删除后不能恢复。我们保存的副本立即删除，语音服务商处的声音按其支持情况覆盖或停用。正在使用它的角色会改用默认声音。'),
        findsOneWidget,
      );
      await tap(tester, confirm('删除'));
      expect(find.text('已删除'), findsOneWidget);
      expect(find.text('妈妈的声音'), findsNothing);
      expect(find.text('还可以录制 3 个（最多 3 个）'), findsOneWidget);
      expect(account().agents.first.voiceId, isNull);
      await expireMessages(tester);
    });

    testWidgets('at the limit there is no button', (tester) async {
      await open(tester, brand: voiceBrand(limit: 1));
      expect(find.text('已达到上限，删除一个后可以再录。'), findsOneWidget);
      expect(button('录制我的声音'), findsNothing);
    });

    testWidgets('with the feature off voices can still be deleted', (
      tester,
    ) async {
      await open(
        tester,
        brand: voiceBrand(clone: false),
        before: () => app.backend.voiceClone = false,
      );
      expect(find.text('这项功能目前没有开放'), findsOneWidget);
      expect(button('录制我的声音'), findsNothing);
      expect(find.textContaining('还可以录制'), findsNothing);
      await tap(tester, link('删除').first);
      await tap(tester, confirm('删除'));
      expect(find.text('妈妈的声音'), findsNothing);
      await expireMessages(tester);
    });

    testWidgets('empty, and empty with no places', (tester) async {
      await open(tester, before: () => account().clonedVoices.clear());
      expect(find.text('还没有录制过声音'), findsOneWidget);
      expect(button('录制我的声音'), findsOneWidget);

      await open(
        tester,
        brand: voiceBrand(limit: 0),
        before: () => account().clonedVoices.clear(),
      );
      expect(find.text('暂时不能录制新的声音'), findsOneWidget);
      expect(find.byType(FilledButton), findsNothing);
    });

    testWidgets('a failed load can be retried', (tester) async {
      await open(
        tester,
        before: () =>
            app.server.outage = const ApiException(ApiException.network),
      );
      expect(find.text('读取失败，请重试'), findsOneWidget);
      app.server.outage = null;
      await tap(tester, button('重试'));
      expect(find.text('妈妈的声音'), findsOneWidget);
    });

    testWidgets('a voice in training is followed until it is ready', (
      tester,
    ) async {
      await open(tester);
      await toTaken(tester);
      await tap(tester, button('上传并制作'));
      expect(app.location, ToyPaths.voices);
      expect(find.text('正在制作，做好后才能使用'), findsOneWidget);
      expect(find.text('我的声音 3'), findsOneWidget);

      app.now = app.now.add(const Duration(seconds: 9));
      await tester.pump(VoicesPage.pollInterval);
      await tester.pumpAndSettle();
      expect(find.text('正在制作，做好后才能使用'), findsNothing);
      expect(find.text('可以使用'), findsNWidgets(2));
      await expireMessages(tester);
    });
  });

  group('recording', () {
    testWidgets('consent is needed, and the step can be left', (tester) async {
      await open(tester, at: ToyPaths.recordVoice);
      expect(find.text('录音说明'), findsOneWidget);
      expect(find.text('隐私政策'), findsOneWidget);
      expect(enabled(tester, button('下一步')), isFalse);
      expect(kit.microphone.permissionRequests, 0);
      await tap(tester, find.byType(RoundCheck));
      await tap(tester, button('下一步'));
      expect(find.text('需要用到麦克风'), findsOneWidget);
      // Back goes one step, not out.
      await tap(tester, find.byType(BackCircleButton));
      expect(find.text('录音说明'), findsOneWidget);
    });

    testWidgets('records, plays back and uploads', (tester) async {
      await open(tester);
      await toReading(tester);
      expect(find.textContaining('今天天气真好'), findsOneWidget);
      await kit.speak(tester, 5);
      expect(find.text('已录 5 秒 / 最多 40 秒'), findsOneWidget);
      expect(enabled(tester, button('读完了')), isFalse);
      await kit.speak(tester, 7);
      await tap(tester, button('读完了'));
      expect(find.text('录好了（12 秒）'), findsOneWidget);
      await tester.tap(find.byTooltip('听一听'));
      await tester.pump();
      expect(kit.player.loaded.single, kit.sources.single.uri);
      kit.player.finish();
      await tester.pumpAndSettle();

      await tap(tester, button('上传并制作'));
      expect(app.location, ToyPaths.voices);
      expect(find.text('已开始制作'), findsOneWidget);
      expect(kit.sources.single.disposed, isTrue);
      expect(account().clonedVoices.first.voice.language, 'zh-CN');
      await expireMessages(tester);
    });

    testWidgets('reads the passage of the recording language', (tester) async {
      await open(tester, at: ToyPaths.recordVoice);
      await tap(tester, find.text('English'));
      await tap(tester, find.byType(RoundCheck));
      await tap(tester, button('下一步'));
      await tap(tester, button('开始录音'));
      expect(find.textContaining('What a lovely day'), findsOneWidget);
    });

    testWidgets('record again discards the take', (tester) async {
      await open(tester);
      await toTaken(tester);
      await tap(tester, link('重新录'));
      expect(find.text('这段录音已丢弃'), findsOneWidget);
      expect(kit.sources.single.disposed, isTrue);
      expect(button('开始录音'), findsOneWidget);
      await expireMessages(tester);
    });

    testWidgets('too long, and leaving the app, discard', (tester) async {
      await open(tester);
      await toReading(tester);
      await kit.speak(tester, 41);
      expect(find.text('时间到了，请重新录'), findsOneWidget);
      expect(kit.microphone.recording, isFalse);
      await expireMessages(tester);

      await tap(tester, button('开始录音'));
      await kit.speak(tester, 12);
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
      await tester.pumpAndSettle();
      expect(find.text('录音已停止，请重新录'), findsOneWidget);
      expect(kit.microphone.recording, isFalse);
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
      await tester.pumpAndSettle();
      await expireMessages(tester);
    });

    testWidgets('leaving the page stops the microphone', (tester) async {
      await open(tester);
      await toReading(tester);
      await app.goTo(tester, AppPaths.devices);
      expect(kit.microphone.recording, isFalse);
      expect(kit.microphone.disposals, 1);
      await expireMessages(tester);
    });

    testWidgets('a refused microphone offers the settings', (tester) async {
      await open(tester);
      kit.microphone.grant = false;
      await toReading(tester);
      expect(find.text('没有麦克风权限，不能录音'), findsOneWidget);
      await tap(tester, link('去系统设置打开麦克风'));
      expect(kit.settingsOpened, 1);
      await expireMessages(tester);
    });

    testWidgets('a busy microphone says so', (tester) async {
      await open(tester);
      kit.microphone.failToStart = true;
      await toReading(tester);
      expect(find.text('现在不能录音，请稍后再试'), findsOneWidget);
      await expireMessages(tester);
    });

    for (final (code, status, text) in [
      (ErrorCode.audioTooShort, 422, '录音太短了，请重新录'),
      (ErrorCode.audioTooLong, 422, '录音太长了，请重新录'),
      (ErrorCode.audioTooNoisy, 422, '周围太吵了，请换个安静的地方重录'),
      (ErrorCode.uploadTooLarge, 413, '文件太大了，超过了大小限制'),
      (ErrorCode.uploadUnsupportedType, 415, '这个文件格式不支持'),
      (ErrorCode.voiceCloneUnavailable, 503, '暂时不能制作新的声音，请稍后再试'),
      (ErrorCode.requestRateLimited, 429, '操作太频繁了，请稍等一会儿再试'),
      (ErrorCode.appFeatureDisabled, 403, '这项功能目前没有开放'),
    ]) {
      testWidgets('a refused upload says why: ${code.toJson()}', (
        tester,
      ) async {
        await open(tester);
        await toTaken(tester);
        app.backend.cloneRefusal = ApiException.known(code, status);
        await tap(tester, button('上传并制作'));
        expect(find.text('这次没有成功'), findsOneWidget);
        expect(find.text(text), findsOneWidget);
        await tap(tester, button('重新录'));
        expect(button('开始录音'), findsOneWidget);
      });
    }

    testWidgets('the limit reached meanwhile', (tester) async {
      await open(tester);
      await toTaken(tester);
      app.backend.voiceCloneLimit = 1;
      await tap(tester, button('上传并制作'));
      expect(find.text('已达到上限，删除一个后可以再录。'), findsOneWidget);
      await tap(tester, button('知道了'));
      expect(app.location, ToyPaths.voices);
    });

    testWidgets('no answer goes back to the list', (tester) async {
      await open(tester);
      await toTaken(tester);
      app.server.outage = const ApiException(ApiException.timeout);
      await tap(tester, button('上传并制作'));
      expect(app.location, ToyPaths.voices);
      expect(find.text('未收到保存结果，请刷新资料确认，勿重复提交'), findsOneWidget);
      await expireMessages(tester);
    });

    testWidgets('leaving during the upload asks first', (tester) async {
      await open(tester);
      await toTaken(tester);
      final answer = Completer<void>();
      app.server.hold = answer.future;
      await tester.tap(button('上传并制作'));
      await tester.pump(const Duration(milliseconds: 300));
      expect(find.text('正在上传…'), findsOneWidget);
      await tester.tap(find.byType(BackCircleButton));
      await tester.pump(const Duration(milliseconds: 500));
      expect(find.text('这段录音会丢弃。'), findsOneWidget);
      await tester.tap(confirm('退出'));
      await tester.pump(const Duration(seconds: 1));
      expect(app.location, ToyPaths.voices);
      answer.complete();
      await tester.pumpAndSettle();
    });

    testWidgets('full or switched off at the door', (tester) async {
      await open(tester, at: ToyPaths.recordVoice, brand: voiceBrand(limit: 1));
      expect(find.text('已达到上限，删除一个后可以再录。'), findsOneWidget);

      await open(
        tester,
        at: ToyPaths.recordVoice,
        brand: voiceBrand(clone: false),
      );
      expect(find.text('这项功能目前没有开放'), findsOneWidget);
      expect(find.byType(FilledButton), findsNothing);
    });
  });

  group('characters', () {
    testWidgets('own voices come first, and only ready ones are chosen', (
      tester,
    ) async {
      await open(tester, at: ToyPaths.createAgent);
      await tap(tester, row('声音'));
      expect(find.text('爸爸的声音'), findsOneWidget);
      expect(find.text('制作失败'), findsOneWidget);
      expect(
        tester.getTopLeft(find.text('妈妈的声音')).dy,
        lessThan(tester.getTopLeft(find.text('暖暖')).dy),
      );
      // A voice that failed cannot be chosen.
      expect(tester.widget<ListRow>(row('爸爸的声音')).onTap, isNull);
      expect(app.location, startsWith('/agents/voices'));
      await tap(tester, row('妈妈的声音'));
      expect(app.location, ToyPaths.createAgent);
      expect(find.text('妈妈的声音'), findsOneWidget);
    });

    testWidgets('leads to my voices and back', (tester) async {
      await open(tester, at: ToyPaths.createAgent);
      await tap(tester, row('声音'));
      await tap(tester, row('录制和管理我的声音'));
      expect(find.byType(VoicesPage), findsOneWidget);
      await tap(tester, link('删除').first);
      await tap(tester, confirm('删除'));
      await expireMessages(tester);
      await tap(tester, find.byType(BackCircleButton).last);
      expect(find.byType(VoicesPage), findsNothing);
      expect(find.text('妈妈的声音'), findsNothing);
    });

    testWidgets('switched off, the old voice is flagged', (tester) async {
      await open(
        tester,
        at: ToyPaths.editAgent(FakeSeed.explorerId),
        brand: voiceBrand(clone: false),
        before: () {
          final agent = account().agents.first;
          account().agents[0] = agent.copyWith(voiceId: FakeSeed.momVoiceId);
        },
      );
      expect(find.text('原来的声音现在不可用，请重新选择'), findsOneWidget);
      await tap(tester, row('声音'));
      expect(find.text('妈妈的声音'), findsNothing);
      expect(find.text('录制和管理我的声音'), findsNothing);
    });

    testWidgets('the list says when the character uses my voice', (
      tester,
    ) async {
      await open(
        tester,
        at: ToyPaths.agentsForDevice(FakeSeed.rocketId),
        before: () {
          final agent = account().agents.first;
          account().agents[0] = agent.copyWith(voiceId: FakeSeed.momVoiceId);
        },
      );
      expect(find.textContaining('带着孩子认识大自然 · 我的声音'), findsOneWidget);
    });
  });

  group('entry from me', () {
    testWidgets('opens my voices and returns', (tester) async {
      await open(tester, at: AppPaths.profile);
      expect(find.text('2 个'), findsOneWidget);
      await tap(tester, row('我的声音'));
      expect(find.byType(VoicesPage), findsOneWidget);
      await tap(tester, find.byType(BackCircleButton));
      expect(app.location, AppPaths.profile);
    });

    testWidgets('is hidden with the feature off and nothing saved', (
      tester,
    ) async {
      await open(
        tester,
        at: AppPaths.profile,
        brand: voiceBrand(clone: false, voiceprint: false),
        before: () {
          account().clonedVoices.clear();
          account().members.clear();
        },
      );
      expect(find.text('我的声音'), findsNothing);
      expect(find.text('家庭成员'), findsNothing);
    });

    testWidgets('deleting the account names what goes with it', (tester) async {
      await open(tester, at: AppPaths.deleteAccount);
      expect(find.text('你录制的声音、家庭成员资料和声纹会一起删除'), findsOneWidget);
    });
  });
}
