import 'package:aiiot_app/core/api/api.dart';
import 'package:aiiot_app/core/fake/fake_backend.dart';
import 'package:aiiot_app/core/fake/fake_seed.dart';
import 'package:aiiot_app/core/routing/app_paths.dart';
import 'package:aiiot_app/core/widgets/code_input.dart';
import 'package:aiiot_app/core/widgets/toy_avatar.dart';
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
    testWidgets('shows each toy with its state and character', (tester) async {
      await open(tester);
      expect(find.text('2 个玩具，1 个在线'), findsOneWidget);
      expect(find.text('小满的熊'), findsOneWidget);
      expect(find.text('正在扮演 故事熊'), findsOneWidget);
      expect(find.text('在线'), findsOneWidget);
      expect(find.text('书房的火箭'), findsOneWidget);
      expect(find.text('离线 · 5 小时前'), findsOneWidget);
      expect(
        tester
            .widgetList<ToyAvatar>(find.byType(ToyAvatar))
            .map((avatar) => avatar.awake),
        [true, false],
      );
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
    });

    testWidgets('a failed first load can be retried', (tester) async {
      app = Harness();
      await app.signIn();
      app.server.outage = const ApiException(ApiException.network);
      await app.pumpApp(tester);
      expect(find.text('没能加载出来'), findsOneWidget);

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
      expect(find.text('20 个玩具，19 个在线'), findsOneWidget);
      await tester.scrollUntilVisible(find.text('玩具 24'), 400);
      expect(find.text('玩具 24'), findsOneWidget);
    });

    testWidgets('an account without toys is told how to add one', (
      tester,
    ) async {
      await open(tester, phone: '+8613900139000');
      expect(find.text('还没有玩具'), findsOneWidget);
      await tester.tap(find.text('添加玩具'));
      await tester.pumpAndSettle();
      expect(app.location, AppPaths.bindDevice);
    });
  });

  group('bind', () {
    Finder codeField() => find.descendant(
      of: find.byType(CodeInput),
      matching: find.byType(TextField),
    );
    Finder submit() => find.widgetWithText(FilledButton, '绑定');

    Future<void> enter(WidgetTester tester, String code) async {
      await tester.enterText(codeField(), code);
      await tester.pumpAndSettle();
      await tester.tap(submit());
      await tester.pumpAndSettle();
    }

    testWidgets('a right code adds the toy to the list', (tester) async {
      await open(tester);
      await tester.tap(find.text('添加玩具'));
      await tester.pumpAndSettle();
      expect(tester.widget<FilledButton>(submit()).onPressed, isNull);

      await tester.enterText(
        find.widgetWithText(TextField, '给它起个名字（选填）'),
        ' 跳跳 ',
      );
      await enter(tester, FakeSeed.rabbitCode);
      expect(find.text('跳跳 来啦！'), findsOneWidget);

      await tester.tap(find.text('完成'));
      await tester.pumpAndSettle();
      expect(app.location, AppPaths.devices);
      expect(find.text('跳跳'), findsOneWidget);
      expect(find.text('3 个玩具，2 个在线'), findsOneWidget);
    });

    testWidgets('without a name the toy keeps its product name', (
      tester,
    ) async {
      await open(tester, at: AppPaths.bindDevice);
      await enter(tester, FakeSeed.whaleCode);
      expect(find.text('泡泡鲸 来啦！'), findsOneWidget);
    });

    testWidgets('tapping the boxes keeps typing at the end', (tester) async {
      await open(tester, at: AppPaths.bindDevice);
      await tester.enterText(codeField(), '12345');
      await tester.tapAt(tester.getTopLeft(codeField()) + const Offset(9, 9));
      await tester.pumpAndSettle();
      final field = tester.widget<TextField>(codeField());
      expect(field.controller!.selection.baseOffset, 5);
    });

    testWidgets('says what is wrong with a code', (tester) async {
      await open(tester, at: AppPaths.bindDevice);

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
      expect(find.text('网络太慢了，请稍后重试'), findsOneWidget);
    });
  });
}
