import 'package:aiiot_app/core/api/api.dart';
import 'package:aiiot_app/core/avatar/avatar_picker.dart';
import 'package:aiiot_app/core/brand/brand_config.dart';
import 'package:aiiot_app/core/fake/fake_backend.dart';
import 'package:aiiot_app/core/routing/app_paths.dart';
import 'package:aiiot_app/core/widgets/app_scaffold.dart';
import 'package:aiiot_app/core/widgets/cards.dart';
import 'package:aiiot_app/core/widgets/controls.dart';
import 'package:aiiot_app/features/profile/domain/account.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:package_info_plus/package_info_plus.dart';

import '../../support/harness.dart';

void main() {
  late Harness app;
  PlatformException? pickerError;

  setUp(() {
    pickerError = null;
    PackageInfo.setMockInitialValues(
      appName: 'aiiot',
      packageName: 'test',
      version: '1.2.3',
      buildNumber: '1',
      buildSignature: '',
    );
  });

  Future<void> open(
    WidgetTester tester, {
    String? at,
    Locale locale = const Locale('zh', 'CN'),
    BrandConfig brand = testBrand,
    void Function()? before,
  }) async {
    app = Harness(
      locale: locale,
      brand: brand,
      overrides: [
        photoReaderProvider.overrideWithValue((_) async {
          if (pickerError case final error?) throw error;
          return null;
        }),
      ],
    );
    await app.signIn();
    before?.call();
    await app.pumpApp(tester, at: at ?? AppPaths.profile);
  }

  Future<void> tap(WidgetTester tester, Finder finder) async {
    await tester.ensureVisible(finder);
    await tester.pumpAndSettle();
    await tester.tap(finder);
    await tester.pumpAndSettle();
  }

  Finder button(String label) => find.widgetWithText(FilledButton, label);
  Finder textButton(String label) => find.widgetWithText(TextButton, label);
  final field = find.byType(TextField);
  final back = find.byType(BackCircleButton);
  User demo() => app.backend.accounts.values.first.user;

  group('me', () {
    testWidgets('shows the account, devices and version', (tester) async {
      await open(tester);
      expect(find.text('小满妈妈'), findsOneWidget);
      expect(find.text('138****8000 · 2 台设备'), findsOneWidget);
      expect(find.text('版本 1.2.3'), findsOneWidget);
      expect(find.text('帮助与支持'), findsNothing);
      // The brand has both features off, but the account still has data.
      expect(find.text('我的声音'), findsOneWidget);
      expect(find.text('2 个'), findsOneWidget);
      expect(find.text('家庭成员'), findsOneWidget);
      expect(find.text('3 人'), findsOneWidget);
    });

    testWidgets('links to support when the brand has it', (tester) async {
      await open(
        tester,
        brand: const BrandConfig(
          name: 'x',
          primaryColor: Color(0xFF1F7A6C),
          themeMode: ThemeMode.light,
          features: {},
          supportUrl: 'https://www.example.com/support',
        ),
      );
      expect(find.text('帮助与支持'), findsOneWidget);
    });

    testWidgets('keeps the account when reloading fails', (tester) async {
      await open(
        tester,
        before: () =>
            app.server.outage = const ApiException(ApiException.network),
      );
      expect(find.text('小满妈妈'), findsOneWidget);
      expect(find.text('138****8000'), findsOneWidget);
      app.server.outage = null;
      await tap(tester, find.text('账号资料没有刷新成功。点此重试'));
      expect(find.text('账号资料没有刷新成功。点此重试'), findsNothing);
      expect(find.text('138****8000 · 2 台设备'), findsOneWidget);
    });
  });

  group('account', () {
    testWidgets('saves a new name', (tester) async {
      await open(tester, at: AppPaths.editProfile);
      await tester.enterText(field, ' 新名字 ');
      await tester.pumpAndSettle();
      await tap(tester, button('保存'));
      expect(demo().nickname, '新名字');
      expect(app.session.current!.user.nickname, '新名字');
      expect(find.text('保存成功'), findsOneWidget);
    });

    testWidgets('requires a name and asks before discarding', (tester) async {
      await open(tester);
      await tap(tester, find.text('小满妈妈'));
      await tester.enterText(field, '');
      await tester.pumpAndSettle();
      await tap(tester, button('保存'));
      expect(find.text('请输入用户昵称'), findsWidgets);
      expect(demo().nickname, '小满妈妈');
      await tap(tester, back);
      expect(find.text('放弃修改？'), findsOneWidget);
      await tap(tester, button('放弃'));
      expect(app.location, AppPaths.profile);
    });

    testWidgets('an unanswered save is uncertain', (tester) async {
      await open(tester, at: AppPaths.editProfile);
      app.server.outage = const ApiException(ApiException.timeout);
      await tester.enterText(field, '甲');
      await tester.pumpAndSettle();
      await tap(tester, button('保存'));
      expect(find.text('未收到保存结果，请刷新资料确认，勿重复提交'), findsOneWidget);
    });

    testWidgets('says when the camera may not be used', (tester) async {
      pickerError = PlatformException(code: 'camera_access_denied');
      await open(tester, at: AppPaths.editProfile);
      await tap(tester, textButton('更换头像'));
      await tap(tester, find.text('拍照'));
      await tap(tester, button('继续'));
      expect(find.textContaining('没有权限访问'), findsOneWidget);
    });
  });

  group('delete the account', () {
    Future<void> confirm(WidgetTester tester) async {
      await tester.enterText(field, '138 0013 8000');
      await tester.pumpAndSettle();
      await tap(tester, find.byType(RoundCheck));
      await tap(tester, textButton('确认注销账号'));
      await tap(tester, button('确认注销'));
    }

    bool enabled(WidgetTester tester) =>
        tester.widget<TextButton>(textButton('确认注销账号')).onPressed != null;

    testWidgets('needs the account and the tick', (tester) async {
      await open(tester, at: AppPaths.deleteAccount);
      expect(find.byType(NumberedList), findsOneWidget);
      expect(enabled(tester), isFalse);
      await tester.enterText(field, '13900000000');
      await tester.pumpAndSettle();
      expect(find.text('输入的账号和你现在登录的账号不一致'), findsOneWidget);
      await tester.enterText(field, '13800138000');
      await tester.pumpAndSettle();
      expect(enabled(tester), isFalse);
      await tap(tester, find.byType(RoundCheck));
      expect(enabled(tester), isTrue);
    });

    testWidgets('deletes and leads to sign-in', (tester) async {
      await open(tester, at: AppPaths.deleteAccount);
      final id = demo().id;
      await confirm(tester);
      expect(app.backend.accounts.containsKey(id), isFalse);
      expect(app.session.current, isNull);
      expect(app.location, AppPaths.login);
      expect(find.text('账号已注销'), findsOneWidget);
    });

    testWidgets('an unanswered deletion is checked, not repeated', (
      tester,
    ) async {
      await open(tester, at: AppPaths.deleteAccount);
      app.server.outage = const ApiException(ApiException.timeout);
      await confirm(tester);
      expect(find.textContaining('尚未确认注销结果'), findsOneWidget);
      expect(enabled(tester), isFalse);

      app.server.outage = null;
      await tap(tester, textButton('重新检查账号状态'));
      expect(find.text('账号还在，没有注销'), findsOneWidget);
      expect(enabled(tester), isTrue);
    });

    testWidgets('checking finds a deletion that had happened', (tester) async {
      await open(tester, at: AppPaths.deleteAccount);
      app.server.outage = const ApiException(ApiException.timeout);
      await confirm(tester);
      app.backend.deleteAccount(demo().id);
      app.server.outage = null;
      await tap(tester, textButton('重新检查账号状态'));
      expect(app.location, AppPaths.login);
    });
  });

  testWidgets('the language is chosen in the settings', (tester) async {
    await open(tester, at: AppPaths.settings);
    expect(find.text('跟随系统'), findsOneWidget);
    await tap(tester, find.text('English'));
    expect(find.text('Settings'), findsOneWidget);
    await tap(tester, find.text('System default'));
    expect(find.text('通用设置'), findsOneWidget);
  });

  testWidgets('about lists the terms and licences', (tester) async {
    await open(
      tester,
      at: AppPaths.legal,
      brand: const BrandConfig(
        name: '小伴',
        primaryColor: Color(0xFF1F7A6C),
        themeMode: ThemeMode.dark,
        features: {},
        termsUrl: 'https://www.example.com/terms',
        privacyUrl: 'https://www.example.com/privacy',
      ),
    );
    expect(find.text('版本 1.2.3'), findsOneWidget);
    expect(find.text('服务协议'), findsOneWidget);
    expect(find.text('隐私政策'), findsOneWidget);
    await tap(tester, find.text('开源许可'));
    expect(find.byType(LicensePage), findsOneWidget);
  });

  testWidgets('English fits a 390 point screen', (tester) async {
    await open(tester, locale: const Locale('en'));
    for (final path in [
      AppPaths.profile,
      AppPaths.editProfile,
      AppPaths.settings,
      AppPaths.legal,
      AppPaths.deleteAccount,
    ]) {
      await app.goTo(tester, path);
      expect(tester.takeException(), isNull, reason: path);
    }
  });

  test('phone numbers are shown without +86 and masked', () {
    User user({String? phone, String? email}) => User(
      id: 'x',
      nickname: 'n',
      phone: phone,
      email: email,
      createdAt: DateTime(2026),
    );
    final phone = user(phone: FakeBackend.demoPhone);
    expect(maskedAccount(phone), '138****8000');
    expect(isAccountName(phone, '+86 138-0013-8000'), isTrue);
    expect(maskedAccount(user(phone: '+14155550100')), '+14****0100');
    final email = user(email: 'a@example.com');
    expect(maskedAccount(email), 'a@example.com');
    expect(isAccountName(email, ' A@Example.com '), isTrue);
    expect(isAccountName(email, ''), isFalse);
  });
}
