import 'package:aiiot_app/core/api/api.dart';
import 'package:aiiot_app/core/audio/audio_engine.dart';
import 'package:aiiot_app/core/avatar/avatar_picker.dart';
import 'package:aiiot_app/core/brand/brand_config.dart';
import 'package:aiiot_app/core/brand/brand_controller.dart';
import 'package:aiiot_app/core/fake/fake_seed.dart';
import 'package:aiiot_app/core/routing/app_paths.dart';
import 'package:aiiot_app/core/widgets/app_icons.dart';
import 'package:aiiot_app/core/widgets/app_scaffold.dart';
import 'package:aiiot_app/core/widgets/buttons.dart';
import 'package:aiiot_app/core/widgets/cards.dart';
import 'package:aiiot_app/core/widgets/controls.dart';
import 'package:aiiot_app/core/widgets/inputs.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/misc.dart' show Override;
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import '../../support/harness.dart';
import 'support.dart';

/// The brand after custom characters were switched off.
class _SwitchedOff implements BrandRepository {
  const _SwitchedOff();

  @override
  Future<Brand> fetch() async => const Brand(
    name: '小伴',
    primaryColor: '#1F7A6C',
    darkMode: DarkMode.light,
    features: ['sms_login'],
    defaultLocale: 'zh-CN',
    supportedLocales: ['zh-CN'],
    phoneCallingCodes: ['+86'],
    regions: [],
    termsVersion: '1',
    voiceCloneLimit: 0,
  );
}

void main() {
  late Harness app;
  late FakeAudioEngine engine;
  Uint8List? photo;

  Future<void> open(
    WidgetTester tester, {
    String? at,
    String? phone,
    Locale locale = const Locale('zh', 'CN'),
    void Function()? before,
    BrandConfig brand = testBrand,
    List<Override> more = const [],
  }) async {
    engine = FakeAudioEngine();
    app = Harness(
      locale: locale,
      brand: brand,
      overrides: [
        audioEngineProvider.overrideWithValue(() => engine),
        photoReaderProvider.overrideWithValue((_) async => photo),
        ...more,
      ],
    );
    phone == null ? await app.signIn() : await app.signIn(phone: phone);
    before?.call();
    await app.pumpApp(tester, at: at ?? AppPaths.agents);
  }

  Future<void> tap(WidgetTester tester, Finder finder) async {
    await tester.ensureVisible(finder);
    await tester.pumpAndSettle();
    await tester.tap(finder);
    await tester.pumpAndSettle();
  }

  Finder row(String title) => find.widgetWithText(ListRow, title);
  Finder button(String label) => find.widgetWithText(FilledButton, label);
  Finder textButton(String label) => find.widgetWithText(TextButton, label);
  Finder field(String label) => find.descendant(
    of: find.widgetWithText(LabeledField, label),
    matching: find.byType(TextField),
  );
  final back = find.byType(BackCircleButton);

  Future<void> enter(WidgetTester tester, String label, String text) async {
    await tester.ensureVisible(field(label));
    await tester.enterText(field(label), text);
    await tester.pumpAndSettle();
  }

  List<Agent> own() => app.backend.accounts.values.first.agents;
  String? toyAgent() =>
      app.backend.accounts.values.first.devices.first.detail.agent?.name;

  final forBear = AppPaths.agentsForDevice(FakeSeed.bearId);

  group('list', () {
    testWidgets('shows built-in and own characters', (tester) async {
      await open(tester);
      expect(find.text('角色与声音'), findsOneWidget);
      expect(find.text('更换角色或声音会结束正在进行的对话。'), findsOneWidget);
      for (final name in ['故事熊', '十万个为什么', '小小探险家']) {
        expect(find.text(name), findsOneWidget);
      }
      expect(textButton('复制并修改'), findsNWidgets(4));
    });

    testWidgets('says when there is nothing', (tester) async {
      await open(
        tester,
        phone: '+8613900139000',
        before: () => app.backend.templates.clear(),
      );
      expect(find.text('还没有可选的角色'), findsOneWidget);
      expect(find.text('还没有自建角色'), findsOneWidget);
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
      expect(find.text('故事熊'), findsOneWidget);
    });
  });

  group('for one toy', () {
    testWidgets('tapping a character gives it to the toy', (tester) async {
      await open(tester, at: forBear);
      ListRow of(String name) => tester.widget<ListRow>(row(name));
      expect(of('故事熊').selected, isTrue);
      await tap(tester, row('小小探险家'));
      expect(toyAgent(), '小小探险家');
      expect(of('小小探险家').selected, isTrue);
      expect(find.text('保存成功'), findsOneWidget);
    });

    testWidgets('an unanswered change is reported as uncertain', (
      tester,
    ) async {
      await open(tester, at: forBear);
      app.server.outage = const ApiException(ApiException.timeout);
      await tap(tester, row('小小探险家'));
      expect(find.text('未收到保存结果，请刷新资料确认，勿重复提交'), findsOneWidget);
      expect(toyAgent(), '故事熊');
    });

    testWidgets('only the owner can change it', (tester) async {
      await open(
        tester,
        at: forBear,
        before: () {
          final toy = app.backend.accounts.values.first.devices.first;
          toy.detail = toy.detail.copyWith(bindingRole: BindingRole.member);
        },
      );
      expect(find.text('只有玩具的主人可以更换角色。'), findsOneWidget);
      expect(tester.widget<ListRow>(row('小小探险家')).onTap, isNull);
    });

    testWidgets('an unknown toy says so', (tester) async {
      await open(tester, at: AppPaths.agentsForDevice('nope'));
      expect(find.text('找不到这台设备，它可能已经解绑'), findsOneWidget);
    });

    testWidgets('the current character can be opened and used', (tester) async {
      await open(tester, at: forBear);
      await tap(tester, textButton('当前角色详情'));
      expect(find.text('每晚讲一个温柔的睡前故事'), findsOneWidget);
      expect(
        tester.widget<FilledButton>(button('玩具正在扮演这个角色')).onPressed,
        isNull,
      );
      await tap(tester, back);
      expect(app.location, forBear);
    });
  });

  group('detail', () {
    testWidgets('shows an own character with its personality', (tester) async {
      await open(tester, at: AppPaths.agent(FakeSeed.explorerId));
      expect(find.text('小小探险家'), findsOneWidget);
      expect(find.text('豆丁'), findsOneWidget);
      expect(find.textContaining('自然向导'), findsOneWidget);
      expect(button('编辑角色'), findsOneWidget);
    });

    testWidgets('a missing character says so', (tester) async {
      await open(tester, at: AppPaths.agent('nope'));
      expect(find.text('找不到这个角色，它可能已被删除'), findsOneWidget);
    });
  });

  group('form', () {
    testWidgets('requires a name and a personality', (tester) async {
      await open(tester, at: AppPaths.createAgent);
      await tap(tester, button('保存'));
      expect(find.text('请填写名称'), findsOneWidget);
      expect(find.text('请填写人设'), findsOneWidget);
      expect(own(), hasLength(1));
    });

    testWidgets('creates a character', (tester) async {
      await open(tester);
      await tap(tester, button('新建角色'));
      await enter(tester, '名称', ' 小厨师 ');
      await enter(tester, '人设', '你爱做饭');
      await tap(tester, find.byType(AppSwitch));
      await tap(tester, button('保存'));
      expect(app.location, AppPaths.agents);
      expect(own().first.name, '小厨师');
      expect(own().first.memoryEnabled, isFalse);
      expect(own().first.voiceId, isNull);
      expect(find.text('小厨师'), findsOneWidget);
    });

    testWidgets('limits the name to what the server takes', (tester) async {
      await open(tester, at: AppPaths.createAgent);
      await enter(tester, '名称', '长' * 40);
      expect(
        tester.widget<TextField>(field('名称')).controller!.text,
        hasLength(24),
      );
    });

    testWidgets('a copy starts from the built-in one without its prompt', (
      tester,
    ) async {
      await open(tester);
      await tap(tester, textButton('复制并修改').first);
      expect(tester.widget<TextField>(field('名称')).controller!.text, '故事熊（我的）');
      expect(find.text('官方角色的人设不能复制，请自己写一段。'), findsOneWidget);
      await enter(tester, '人设', '爱讲故事');
      await tap(tester, button('保存'));
      expect(own().first.name, '故事熊（我的）');
      expect(own().first.greeting, '你好呀，今晚想听什么故事？');
      expect(own().first.voiceId, isNotNull);
    });

    testWidgets('shows why saving was refused', (tester) async {
      await open(tester, at: AppPaths.createAgent);
      await enter(tester, '名称', '违规');
      await enter(tester, '人设', 'x');
      await tap(tester, button('保存'));
      expect(find.text('有内容不适合孩子，请修改后再保存'), findsOneWidget);

      app.server.outage = const ApiException(ApiException.timeout);
      await enter(tester, '名称', '好的');
      await tap(tester, button('保存'));
      expect(find.text('未收到保存结果，请刷新资料确认，勿重复提交'), findsOneWidget);
      expect(app.location, AppPaths.createAgent);
    });

    testWidgets('leaving with changes asks first', (tester) async {
      await open(tester);
      await tap(tester, button('新建角色'));
      await enter(tester, '名称', 'a');
      await tap(tester, back);
      expect(find.text('放弃修改？'), findsOneWidget);
      await tap(tester, textButton('取消'));
      expect(app.location, AppPaths.createAgent);
      await tap(tester, back);
      await tap(tester, button('放弃'));
      expect(app.location, AppPaths.agents);
    });

    testWidgets('edits only what changed', (tester) async {
      await open(tester, at: AppPaths.editAgent(FakeSeed.explorerId));
      await enter(tester, '开场白', '');
      await tap(tester, button('保存'));
      expect(own().single.greeting, isEmpty);
      expect(own().single.name, '小小探险家');
      expect(own().single.voiceId, isNotNull);
    });

    testWidgets('a voice that went away must be chosen again', (tester) async {
      await open(
        tester,
        at: AppPaths.editAgent(FakeSeed.explorerId),
        before: () => app.backend.voices.removeWhere((v) => v.name == '豆丁'),
      );
      expect(find.text('原来的声音现在不可用，请重新选择'), findsOneWidget);
    });

    testWidgets('deleting from the detail returns to the list', (tester) async {
      await open(tester);
      await tap(tester, row('小小探险家'));
      await tap(tester, button('编辑角色'));
      await tap(tester, textButton('删除角色'));
      await tap(tester, button('删除'));
      expect(own(), isEmpty);
      expect(app.location, AppPaths.agents);
      expect(find.text('小小探险家'), findsNothing);
      expect(find.text('已删除'), findsOneWidget);
    });

    testWidgets('a picture is cropped, uploaded and saved', (tester) async {
      photo = await samplePicture(tester);
      await open(tester, at: AppPaths.editAgent(FakeSeed.explorerId));
      await tap(tester, textButton('更换头像'));
      await tap(tester, find.text('从手机相册选择'));
      expect(find.textContaining('只读取你选中的'), findsOneWidget);
      // The crop page shows a spinner until the picture is decoded.
      await tester.tap(button('继续'));
      await settleImages(tester);
      await tester.tap(find.text('旋转'));
      await settleImages(tester);
      await tester.tap(button('使用'));
      await settleImages(tester);
      expect(find.text('裁剪头像'), findsNothing);
      await tap(tester, button('保存'));
      expect(own().single.avatarUrl, startsWith('data:image/png'));
    });
  });

  group('voices', () {
    Future<void> openPicker(WidgetTester tester) async {
      await open(tester, at: AppPaths.editAgent(FakeSeed.explorerId));
      await tap(tester, row('声音'));
    }

    testWidgets('lists the voices of the language and returns one', (
      tester,
    ) async {
      await openPicker(tester);
      expect(find.text('选择声音'), findsOneWidget);
      expect(find.text('暖暖'), findsOneWidget);
      expect(find.text('Lily'), findsNothing);
      expect(find.textContaining('暂无试听'), findsOneWidget);
      await tap(tester, row('暖暖'));
      expect(find.text('选择声音'), findsNothing);
      expect(find.text('暖暖'), findsOneWidget);
      await tap(tester, button('保存'));
      expect(own().single.voiceId, app.backend.voices.first.id);
    });

    testWidgets('the default voice clears the choice', (tester) async {
      await openPicker(tester);
      await tap(tester, row('默认声音'));
      await tap(tester, button('保存'));
      expect(own().single.voiceId, isNull);
    });

    testWidgets('can be filtered by language', (tester) async {
      await openPicker(tester);
      await tap(tester, row('语言'));
      await tap(tester, find.text('English'));
      expect(find.text('Lily'), findsOneWidget);
      expect(find.text('暖暖'), findsNothing);
    });

    testWidgets('says when a language has none', (tester) async {
      await open(
        tester,
        at: AppPaths.editAgent(FakeSeed.explorerId),
        before: () => app.backend.voices.clear(),
      );
      await tap(tester, row('声音'));
      expect(find.text('这种语言还没有可选的声音'), findsOneWidget);
      await tap(tester, button('查看全部语言'));
      expect(find.text('全部语言'), findsOneWidget);
    });

    testWidgets('plays a sample, stops it and reports failure', (tester) async {
      await openPicker(tester);
      final play = find.bySemanticsLabel('试听 暖暖');
      await tap(tester, play);
      expect(engine.playing, isTrue);
      expect(find.text('选择声音'), findsOneWidget);
      await tap(tester, find.bySemanticsLabel('停止试听 暖暖'));
      expect(engine.playing, isFalse);

      engine.failToLoad = true;
      await tap(tester, play);
      expect(find.text('暂时无法播放'), findsOneWidget);
    });
  });

  group('without the custom characters feature', () {
    const chooseOnly = BrandConfig(
      name: '小伴',
      primaryColor: Color(0xFF1F7A6C),
      themeMode: ThemeMode.light,
      features: {BrandFeature.smsLogin},
    );

    testWidgets('the list only lets the user choose or delete', (tester) async {
      await open(tester, at: forBear, brand: chooseOnly);
      expect(find.text('新建角色'), findsNothing);
      expect(find.text('复制并修改'), findsNothing);
      expect(find.byType(RoundIconButton), findsOneWidget); // Back.
      await tap(tester, row('小小探险家'));
      expect(toyAgent(), '小小探险家');
      await tap(tester, textButton('删除'));
      await tap(tester, button('删除'));
      expect(own(), isEmpty);
      expect(find.text('小小探险家'), findsNothing);
      expect(find.text('我的角色'), findsNothing);
    });

    testWidgets('the detail offers deleting but not editing', (tester) async {
      await open(tester, brand: chooseOnly);
      await tap(tester, row('故事熊'));
      expect(find.text('复制并修改'), findsNothing);
      await tap(tester, back);
      await tap(tester, row('小小探险家'));
      expect(find.text('编辑角色'), findsNothing);
      await tap(tester, textButton('删除角色'));
      await tap(tester, button('删除'));
      expect(own(), isEmpty);
      expect(app.location, AppPaths.agents);
    });

    testWidgets('a form reached by its address says so', (tester) async {
      await open(tester, at: AppPaths.createAgent, brand: chooseOnly);
      expect(find.text('这个功能暂未开放'), findsOneWidget);
      expect(find.byType(TextField), findsNothing);
    });

    testWidgets('a refused save returns to the list', (tester) async {
      await open(
        tester,
        more: [brandRepositoryProvider.overrideWithValue(const _SwitchedOff())],
      );
      await tap(tester, row('小小探险家'));
      await tap(tester, button('编辑角色'));
      app.backend.customAgents = false;
      await enter(tester, '名称', '新名字');
      await tap(tester, button('保存'));
      expect(find.text('这个功能暂未开放'), findsOneWidget);
      expect(app.location, AppPaths.agents);
      expect(own().single.name, '小小探险家');
      // The brand was asked again, so the entries are gone.
      expect(find.text('新建角色'), findsNothing);
    });
  });

  testWidgets('buttons within rows are reachable apart from the row', (
    tester,
  ) async {
    final semantics = tester.ensureSemantics();
    await open(tester, at: forBear);
    expect(
      tester.getSemantics(textButton('复制并修改').first),
      matchesSemantics(
        label: '复制并修改',
        isButton: true,
        isEnabled: true,
        hasEnabledState: true,
        isFocusable: true,
        hasTapAction: true,
        hasFocusAction: true,
      ),
    );
    semantics.dispose();
  });

  testWidgets('English fits a 390 point screen', (tester) async {
    await open(tester, locale: const Locale('en'), at: forBear);
    expect(tester.takeException(), isNull);
    for (final path in [
      AppPaths.agent(FakeSeed.explorerId),
      AppPaths.editAgent(FakeSeed.explorerId),
      '/agents/voices?language=en-US&voice=',
    ]) {
      await app.goTo(tester, path);
      expect(tester.takeException(), isNull, reason: path);
    }
    expect(find.text('Lily'), findsOneWidget);
    expect(find.byType(AppIcon), findsWidgets);
    expect(find.byType(RoundIconButton), findsWidgets);
  });
}
