import 'package:aiiot_app/core/api/api.dart';
import 'package:aiiot_app/core/brand/brand_config.dart';
import 'package:aiiot_app/core/fake/fake_backend.dart';
import 'package:aiiot_app/core/fake/fake_seed.dart';
import 'package:aiiot_app/core/routing/app_paths.dart';
import 'package:aiiot_app/core/widgets/app_scaffold.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import '../../support/harness.dart';

void main() {
  const bear = FakeSeed.bearId;
  const first = '0193f9a0-2000-7000-8000-000000000001';
  const summary = '聊了恐龙为什么会灭绝，还讲了一个睡前故事。';
  final list = AppPaths.deviceSessions(bear);
  final detail = AppPaths.sessionMessages(bear, first);
  late Harness app;

  FakeAccount account() => app.backend.accounts.values.first;

  Future<void> open(
    WidgetTester tester,
    String at, {
    Locale locale = const Locale('zh', 'CN'),
    BrandConfig brand = testBrand,
    void Function()? before,
  }) async {
    app = Harness(locale: locale, brand: brand);
    await app.signIn();
    before?.call();
    await app.pumpApp(tester, at: at);
  }

  Future<void> tap(WidgetTester tester, Finder finder) async {
    await tester.tap(finder);
    await tester.pumpAndSettle();
  }

  Future<void> toEnd(WidgetTester tester) async {
    for (var i = 0; i < 6; i++) {
      await tester.drag(find.byType(ListView).last, const Offset(0, -900));
      await tester.pumpAndSettle();
    }
  }

  Finder delete() => find.text('删除这段对话');

  void asMember() {
    final device = account().device(bear);
    device.detail = device.detail.copyWith(bindingRole: BindingRole.member);
  }

  testWidgets('lists conversations with character and length', (tester) async {
    await open(tester, list);
    expect(find.text('聊天记录只有绑定玩具的家长能看。'), findsOneWidget);
    expect(find.text(summary), findsOneWidget);
    expect(find.text('故事熊 · 7 分钟'), findsWidgets);
  });

  testWidgets('scrolling loads the older ones', (tester) async {
    await open(tester, list);
    final last = account().sessions
        .where((session) => session.deviceId == bear)
        .last;
    expect(find.byKey(ValueKey(last.id)), findsNothing);
    await toEnd(tester);
    expect(find.byKey(ValueKey(last.id)), findsOneWidget);
    expect(find.text('查看更多'), findsNothing);
  });

  testWidgets('a toy without conversations says so', (tester) async {
    await open(tester, list, before: () => account().sessions.clear());
    expect(find.text('还没有聊天记录'), findsOneWidget);
  });

  testWidgets('a failed load can be retried', (tester) async {
    await open(
      tester,
      list,
      before: () =>
          app.server.outage = const ApiException(ApiException.network),
    );
    expect(find.text('读取失败，请重试'), findsOneWidget);
    app.server.outage = null;
    await tap(tester, find.widgetWithText(FilledButton, '重试'));
    expect(find.text(summary), findsOneWidget);
  });

  testWidgets('opens a conversation and goes back', (tester) async {
    await open(tester, list);
    await tap(tester, find.text(summary));
    expect(app.location, detail);
    expect(find.text('对话详情'), findsOneWidget);
    expect(find.textContaining('· 7 分钟'), findsOneWidget);
    expect(find.text('恐龙为什么没有了？'), findsOneWidget);
    // Tool calls are not shown.
    expect(find.text('把音量调到了 30%'), findsNothing);
    // The child speaks from the end side.
    expect(tester.getCenter(find.text('恐龙为什么没有了？')).dx, greaterThan(195));
    await tap(tester, find.byType(BackCircleButton));
    expect(app.location, list);
  });

  testWidgets('names the speaker when the toy knew them', (tester) async {
    await open(tester, detail);
    expect(find.text('小满'), findsOneWidget);
    expect(find.text('孩子'), findsWidgets);
    expect(find.text('说话人'), findsNothing);
    // With voice recognition an unnamed speaker need not be the child.
    await open(tester, detail, brand: voiceBrand());
    expect(find.text('小满'), findsOneWidget);
    expect(find.text('说话人'), findsWidgets);
    expect(find.text('孩子'), findsNothing);
  });

  testWidgets('the header needs no list behind it', (tester) async {
    // Older than the first page of the list.
    const id = 'old';
    await open(
      tester,
      AppPaths.sessionMessages(bear, id),
      before: () {
        final sessions = account().sessions;
        final old = sessions.firstWhere((session) => session.id == first);
        for (var i = 0; i < 30; i++) {
          sessions.add(old.copyWith(id: 's$i'));
        }
        sessions.add(old.copyWith(id: id));
        account().messages[id] = [...account().messages[first]!];
      },
    );
    expect(find.textContaining('· 7 分钟'), findsOneWidget);
  });

  testWidgets('long conversations are paged', (tester) async {
    await open(
      tester,
      detail,
      before: () {
        final messages = account().messages[first]!;
        for (var i = 0; i < 30; i++) {
          messages.add(messages.first.copyWith(id: 'm$i', text: '第 $i 句'));
        }
      },
    );
    await toEnd(tester);
    expect(find.text('第 29 句'), findsOneWidget);
  });

  testWidgets('a conversation without text says so', (tester) async {
    await open(tester, detail, before: () => account().messages[first] = []);
    expect(find.text('这段对话没有保存文字'), findsOneWidget);
  });

  testWidgets('a missing conversation says so', (tester) async {
    await open(tester, AppPaths.sessionMessages(bear, 'nope'));
    expect(find.text('这段对话已经不在了'), findsOneWidget);
  });

  testWidgets('deleting asks first and returns to the list', (tester) async {
    await open(tester, list);
    await tap(tester, find.text(summary));
    await toEnd(tester);
    await tap(tester, delete());
    expect(find.text('删除后不能恢复。'), findsOneWidget);
    await tap(tester, find.text('取消'));
    expect(app.location, detail);

    await tap(tester, delete());
    await tap(tester, find.widgetWithText(FilledButton, '删除'));
    expect(app.location, list);
    expect(find.text('已删除'), findsOneWidget);
    expect(find.text(summary), findsNothing);
    await tester.pump(const Duration(seconds: 5));
  });

  testWidgets('an uncertain delete stays', (tester) async {
    await open(tester, detail);
    await toEnd(tester);
    app.server.outage = const ApiException(ApiException.timeout);
    await tap(tester, delete());
    await tap(tester, find.widgetWithText(FilledButton, '删除'));
    expect(app.location, detail);
    expect(find.text('未收到保存结果，请刷新资料确认，勿重复提交'), findsOneWidget);
    await tester.pump(const Duration(seconds: 5));
  });

  testWidgets('only the owner can delete', (tester) async {
    await open(tester, detail, before: asMember);
    await toEnd(tester);
    expect(delete(), findsNothing);
  });

  testWidgets('English fits a narrow screen', (tester) async {
    await open(tester, list, locale: const Locale('en'));
    tester.view.physicalSize = const Size(320 * 3, 640 * 3);
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
    await app.goTo(tester, detail);
    expect(tester.takeException(), isNull);
  });
}
