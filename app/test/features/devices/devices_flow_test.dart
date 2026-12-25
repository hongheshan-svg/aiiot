import 'package:aiiot_app/app/router.dart';
import 'package:aiiot_app/core/api/api.dart';
import 'package:aiiot_app/core/fake/fake_backend.dart';
import 'package:aiiot_app/core/fake/fake_seed.dart';
import 'package:aiiot_app/core/routing/app_paths.dart';
import 'package:aiiot_app/core/widgets/app_icons.dart';
import 'package:aiiot_app/core/widgets/buttons.dart';
import 'package:aiiot_app/core/widgets/code_input.dart';
import 'package:aiiot_app/core/widgets/inputs.dart';
import 'package:aiiot_app/features/devices/presentation/device_card.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import '../../support/harness.dart';

void main() {
  late Harness app;

  Future<void> open(WidgetTester tester, {String? at, String? phone}) async {
    app = Harness();
    phone == null ? await app.signIn() : await app.signIn(phone: phone);
    await app.pumpApp(tester, at: at);
  }

  group('list', () {
    testWidgets('shows each toy with its state', (tester) async {
      await open(tester);
      expect(find.text('1 台在线'), findsOneWidget);
      expect(find.text('全部 2 台'), findsOneWidget);
      expect(find.text('小满的熊'), findsOneWidget);
      expect(find.text('在线'), findsOneWidget);
      expect(find.text('书房的火箭'), findsOneWidget);
      expect(find.text('离线'), findsOneWidget);
      // Online ones first, two to a row and equally high.
      final cards = find.byType(DeviceCard);
      expect(tester.widgetList<DeviceCard>(cards).map((card) => card.awake), [
        true,
        false,
      ]);
      expect(
        tester.getTopLeft(cards.first).dy,
        tester.getTopLeft(cards.last).dy,
      );
      expect(tester.getSize(cards.first), tester.getSize(cards.last));
    });

    testWidgets('coming back reloads quietly', (tester) async {
      await open(tester);
      await tester.tap(find.text('我的'));
      await tester.pumpAndSettle();
      app.backend.accounts.values.first.devices.removeLast();
      await tester.tap(find.text('首页'));
      await tester.pumpAndSettle();
      expect(find.text('书房的火箭'), findsNothing);
    });

    testWidgets('pulling down reloads', (tester) async {
      await open(tester);
      app.backend.accounts.values.first.devices.removeLast();
      await tester.fling(find.text('小满的熊'), const Offset(0, 400), 1000);
      await tester.pumpAndSettle();
      expect(find.text('书房的火箭'), findsNothing);
      expect(find.text('小满的熊'), findsOneWidget);
    });

    testWidgets('a failed reload keeps the list', (tester) async {
      await open(tester);
      app.server.outage = const ApiException(ApiException.network);
      await tester.fling(find.text('小满的熊'), const Offset(0, 400), 1000);
      await tester.pumpAndSettle();
      expect(find.text('小满的熊'), findsOneWidget);
      expect(find.text('连不上网络，请检查后重试'), findsOneWidget);

      app.server.outage = null;
      await tester.tap(find.text('刷新失败，当前是上次的内容。点此重试'));
      await tester.pumpAndSettle();
      expect(find.textContaining('刷新失败'), findsNothing);
    });

    testWidgets('a failed first load can be retried', (tester) async {
      app = Harness();
      await app.signIn();
      app.server.outage = const ApiException(ApiException.network);
      await app.pumpApp(tester);
      expect(find.text('读取失败，请重试'), findsOneWidget);

      app.server.outage = null;
      await tester.tap(find.text('重试'));
      await tester.pumpAndSettle();
      expect(find.text('小满的熊'), findsOneWidget);
    });

    testWidgets('scrolling loads the next page', (tester) async {
      app = Harness();
      await app.signIn();
      final devices = app.backend.accounts.values.first.devices;
      final template = devices.first;
      for (var i = 0; i < 25; i++) {
        devices.add(
          FakeDevice(
            detail: template.detail.copyWith(id: 'id-$i', name: '玩具 $i'),
            shadow: template.shadow,
            services: template.services,
            firmware: template.firmware,
          ),
        );
      }
      await app.pumpApp(tester);
      expect(find.text('已显示 20 台'), findsOneWidget);
      await tester.scrollUntilVisible(
        find.text('玩具 24'),
        400,
        scrollable: find
            .descendant(
              of: find.byType(CustomScrollView),
              matching: find.byType(Scrollable),
            )
            .first,
      );
      expect(find.text('玩具 24'), findsOneWidget);
    });

    testWidgets('an account without toys is told how to add one', (
      tester,
    ) async {
      await open(tester, phone: '+8613900139000');
      expect(find.text('还没有设备'), findsOneWidget);
      await tester.tap(find.widgetWithText(FilledButton, '添加设备'));
      await tester.pumpAndSettle();
      expect(app.location, AppPaths.bindDevice);
    });
  });

  group('add a toy', () {
    Finder codeField() => find.descendant(
      of: find.byType(CodeInput),
      matching: find.byType(TextField),
    );
    Finder button(String label) => find.widgetWithText(FilledButton, label);
    Finder submit() => button('绑定');

    Future<void> tap(WidgetTester tester, Finder finder) async {
      await tester.tap(finder);
      await tester.pumpAndSettle();
    }

    Future<void> toCode(WidgetTester tester) =>
        tap(tester, find.text('玩具已经连上 WiFi？输入激活码'));

    Future<void> enter(WidgetTester tester, String code) async {
      await tester.enterText(codeField(), code);
      await tester.pumpAndSettle();
      await tap(tester, submit());
    }

    final back = find.byWidgetPredicate(
      (widget) => widget is RoundIconButton && widget.icon == AppIcons.back,
    );

    testWidgets('walks through the steps and back', (tester) async {
      await open(tester);
      await tap(
        tester,
        find.byWidgetPredicate(
          (widget) => widget is RoundIconButton && widget.icon == AppIcons.plus,
        ),
      );
      expect(find.text('第 1 步，共 4 步'), findsOneWidget);
      expect(find.text('打开玩具'), findsOneWidget);

      await tap(tester, button('下一步'));
      expect(find.text('用玩具热点连 WiFi'), findsOneWidget);
      expect(find.textContaining('192.168.4.1'), findsOneWidget);
      await tap(tester, button('去输入激活码'));
      expect(find.text('绑定 AI 玩具'), findsOneWidget);

      await tap(tester, back);
      expect(find.text('用玩具热点连 WiFi'), findsOneWidget);
      // The system's back gesture does the same.
      await tester.binding.handlePopRoute();
      await tester.pumpAndSettle();
      expect(find.text('打开玩具'), findsOneWidget);
      await tap(tester, back);
      expect(app.location, AppPaths.devices);
    });

    testWidgets('leaving after typing asks first', (tester) async {
      await open(tester, at: AppPaths.bindDevice);
      await toCode(tester);
      await tester.enterText(codeField(), '12');
      await tester.pumpAndSettle();
      await tap(tester, back);
      await tap(tester, back);
      expect(find.text('要退出吗？'), findsOneWidget);
      await tap(tester, find.text('取消'));
      expect(app.location, AppPaths.bindDevice);
      await tap(tester, back);
      await tap(tester, button('退出'));
      expect(app.location, AppPaths.devices);
    });

    testWidgets('a right code adds the toy', (tester) async {
      await open(tester, at: AppPaths.bindDevice);
      await toCode(tester);
      expect(tester.widget<FilledButton>(submit()).onPressed, isNull);

      await tester.enterText(
        find.descendant(
          of: find.byType(LabeledField),
          matching: find.byType(TextField),
        ),
        ' 跳跳 ',
      );
      await enter(tester, FakeSeed.rabbitCode);
      expect(find.text('跳跳 来啦！'), findsOneWidget);
      expect(find.text('第 4 步，共 4 步'), findsOneWidget);

      await tap(tester, button('完成'));
      expect(app.location, startsWith('${AppPaths.devices}/'));
      app.container.read(routerProvider).go(AppPaths.devices);
      await tester.pumpAndSettle();
      expect(find.text('跳跳'), findsOneWidget);
      expect(find.text('2 台在线'), findsOneWidget);
    });

    testWidgets('without a name the toy keeps its product name', (
      tester,
    ) async {
      await open(tester, at: AppPaths.bindDevice);
      await toCode(tester);
      await enter(tester, FakeSeed.whaleCode);
      expect(find.text('泡泡鲸 来啦！'), findsOneWidget);
    });

    testWidgets('tapping the boxes keeps typing at the end', (tester) async {
      await open(tester, at: AppPaths.bindDevice);
      await toCode(tester);
      await tester.enterText(codeField(), '12345');
      await tester.tapAt(tester.getTopLeft(codeField()) + const Offset(9, 9));
      await tester.pumpAndSettle();
      final field = tester.widget<TextField>(codeField());
      expect(field.controller!.selection.baseOffset, 5);
    });

    testWidgets('says what is wrong with a code', (tester) async {
      await open(tester, at: AppPaths.bindDevice);
      await toCode(tester);

      await tester.enterText(codeField(), '123');
      await tester.testTextInput.receiveAction(TextInputAction.done);
      await tester.pumpAndSettle();
      expect(find.text('请输入 6 位数字'), findsOneWidget);

      await enter(tester, '999999');
      expect(find.text('没有玩具在等这个激活码，请核对数字'), findsOneWidget);

      // The message goes away as soon as the code is edited.
      await tester.enterText(codeField(), '99999');
      await tester.pumpAndSettle();
      expect(find.text('没有玩具在等这个激活码，请核对数字'), findsNothing);

      await enter(tester, '000000');
      expect(find.textContaining('激活码已过期'), findsOneWidget);
      await enter(tester, '111111');
      expect(find.textContaining('已有主人'), findsOneWidget);

      app.server.outage = const ApiException(ApiException.timeout);
      await enter(tester, FakeSeed.rabbitCode);
      expect(find.text('未收到保存结果，请刷新资料确认，勿重复提交'), findsOneWidget);
    });
  });
}
