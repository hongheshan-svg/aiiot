import 'package:aiiot_app/core/brand/brand_config.dart';
import 'package:aiiot_app/core/fake/fake_backend.dart';
import 'package:aiiot_app/core/routing/app_paths.dart';
import 'package:aiiot_app/core/session/session_store.dart';
import 'package:aiiot_app/features/auth/data/auth_service.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import '../../support/harness.dart';

void main() {
  Finder field(String label) => find.widgetWithText(TextFormField, label);
  Finder button(String label) => find.widgetWithText(FilledButton, label);

  Future<void> tapButton(WidgetTester tester, String label) async {
    await tester.ensureVisible(button(label));
    await tester.tap(button(label));
    await tester.pumpAndSettle();
  }

  Future<void> agree(WidgetTester tester) async {
    await tester.ensureVisible(find.byType(Checkbox));
    await tester.tap(find.byType(Checkbox));
    await tester.pumpAndSettle();
  }

  testWidgets('signs in with an SMS code', (tester) async {
    final app = Harness();
    await app.pumpApp(tester);
    expect(app.location, AppPaths.login);
    expect(find.textContaining('验证码固定为 123456'), findsOneWidget);

    await tester.enterText(field('手机号'), '138 0013 8000');
    await tester.tap(find.text('获取验证码'));
    await tester.pump();
    await tester.pump();
    expect(find.text('60 秒后重发'), findsOneWidget);
    await tester.pump(const Duration(seconds: 60));
    expect(find.text('获取验证码'), findsOneWidget);

    await tester.enterText(field('验证码'), '123456');
    await agree(tester);
    await tapButton(tester, '登录');

    expect(app.location, AppPaths.devices);
    expect(app.session.current?.user.phone, '+8613800138000');
    expect(find.text('小满的熊'), findsOneWidget);
  });

  testWidgets('a wrong code is explained and can be corrected', (tester) async {
    final app = Harness();
    await app.pumpApp(tester);
    await tester.enterText(field('手机号'), '13900139000');
    await tester.enterText(field('验证码'), '654321');
    await agree(tester);
    await tapButton(tester, '登录');
    expect(find.text('验证码不对，请检查后重新输入'), findsOneWidget);
    expect(app.session.current, isNull);

    await tester.enterText(field('验证码'), '123456');
    await tapButton(tester, '登录');
    // A number seen for the first time gets an empty account.
    expect(find.text('还没有玩具'), findsOneWidget);
  });

  testWidgets('checks the input and asks for consent first', (tester) async {
    final app = Harness();
    await app.pumpApp(tester);
    await tapButton(tester, '登录');
    expect(find.text('请输入正确的手机号'), findsOneWidget);
    expect(find.text('请输入 6 位验证码'), findsOneWidget);

    await tester.enterText(field('手机号'), '13800138000');
    await tester.enterText(field('验证码'), '123456');
    await tapButton(tester, '登录');
    expect(find.text('请先阅读并同意用户协议和隐私政策'), findsOneWidget);
    expect(app.session.current, isNull);
  });

  testWidgets('registers with email, signs out and back in', (tester) async {
    final app = Harness();
    await app.pumpApp(tester);
    await tester.ensureVisible(find.text('用邮箱注册新账号'));
    await tester.tap(find.text('用邮箱注册新账号'));
    await tester.pumpAndSettle();

    await tester.enterText(field('怎么称呼你'), '乐乐爸爸');
    await tester.enterText(field('邮箱'), 'Parent@Example.com');
    await tester.enterText(field('密码'), 'short');
    await agree(tester);
    await tapButton(tester, '注册');
    expect(find.text('密码至少 8 位'), findsOneWidget);

    await tester.enterText(field('密码'), 'long enough');
    await tapButton(tester, '注册');
    expect(app.location, AppPaths.devices);
    expect(app.session.current?.user.nickname, '乐乐爸爸');

    await app.container.read(authServiceProvider).signOut();
    await tester.pumpAndSettle();
    expect(app.location, AppPaths.login);
    expect(app.secureStore.values, isEmpty);

    await tester.tap(find.text('邮箱'));
    await tester.pumpAndSettle();
    await tester.enterText(
      find.byType(TextFormField).first,
      'parent@example.com',
    );
    await tester.enterText(field('密码'), 'wrong password');
    await agree(tester);
    await tapButton(tester, '登录');
    expect(find.text('邮箱或密码不对'), findsOneWidget);

    await tester.enterText(field('密码'), 'long enough');
    await tapButton(tester, '登录');
    expect(app.location, AppPaths.devices);
  });

  testWidgets('an email in use is reported', (tester) async {
    final app = Harness();
    await app.pumpApp(tester, at: AppPaths.register);
    await tester.enterText(field('怎么称呼你'), '某人');
    await tester.enterText(field('邮箱'), FakeBackend.demoEmail);
    await tester.enterText(field('密码'), 'long enough');
    await agree(tester);
    await tapButton(tester, '注册');
    expect(find.text('这个邮箱已经注册过了，请直接登录'), findsOneWidget);
  });

  testWidgets('restores the session of the last launch', (tester) async {
    final first = Harness();
    await first.signIn(phone: '+8613900139000');

    // A new backend too: the fake forgets its state with the process.
    final second = Harness(secureStore: first.secureStore);
    await second.session.restore();
    await second.pumpApp(tester);
    expect(second.location, AppPaths.devices);
    expect(find.text('还没有玩具'), findsOneWidget);
  });

  testWidgets('an unreadable stored session leads to sign-in', (tester) async {
    final app = Harness();
    app.secureStore.values['aiiot.session'] = '{broken';
    await app.session.restore();
    await app.pumpApp(tester);
    expect(app.location, AppPaths.login);
    expect(app.secureStore.values, isEmpty);
  });

  testWidgets('an expired access token is refreshed unnoticed', (tester) async {
    final app = Harness();
    await app.signIn();
    app.now = app.now.add(const Duration(minutes: 16));
    await app.pumpApp(tester);
    expect(find.text('小满的熊'), findsOneWidget);
    expect(app.backend.refreshCount, 1);
  });

  testWidgets('an expired refresh token leads to sign-in', (tester) async {
    final app = Harness();
    await app.signIn();
    app.now = app.now.add(const Duration(days: 31));
    await app.pumpApp(tester);
    expect(find.text('登录已过期，请重新登录'), findsOneWidget);
    expect(app.session.lastEnd, SessionEnd.expired);
  });

  testWidgets('returns to the requested page after sign-in', (tester) async {
    final app = Harness();
    await app.pumpApp(tester, at: AppPaths.settings);
    expect(app.location, startsWith(AppPaths.login));
    await app.signIn();
    await tester.pumpAndSettle();
    expect(app.location, AppPaths.settings);
  });

  testWidgets('offers only the methods the brand has', (tester) async {
    final app = Harness(
      locale: const Locale('en'),
      brand: const BrandConfig(
        name: 'Toy Pal',
        primaryColor: Color(0xFF3355AA),
        themeMode: ThemeMode.light,
        features: {BrandFeature.emailLogin},
      ),
    );
    await app.pumpApp(tester);
    expect(find.text('Toy Pal'), findsOneWidget);
    expect(find.byType(SegmentedButton<BrandFeature>), findsNothing);
    expect(field('Email'), findsOneWidget);
    expect(find.text('Get code'), findsNothing);
  });
}
