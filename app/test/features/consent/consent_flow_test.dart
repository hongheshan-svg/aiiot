import 'dart:async';

import 'package:aiiot_app/core/brand/brand_controller.dart';
import 'package:aiiot_app/core/consent/consent_store.dart';
import 'package:aiiot_app/core/routing/app_paths.dart';
import 'package:aiiot_app/core/session/session_store.dart';
import 'package:aiiot_app/core/widgets/brand_mark.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import '../../support/harness.dart';
import '../../support/http_stub.dart';

void main() {
  Finder button(String label) => find.widgetWithText(FilledButton, label);

  Future<void> tap(WidgetTester tester, Finder finder) async {
    await tester.ensureVisible(finder);
    await tester.tap(finder);
    await tester.pumpAndSettle();
  }

  testWidgets('comes first and is remembered', (tester) async {
    final app = Harness(consented: false);
    await app.pumpApp(tester);
    expect(app.location, AppPaths.consent);
    expect(find.text('服务协议和隐私政策'), findsOneWidget);
    expect(find.byType(BrandMark), findsNothing);

    await tap(tester, button('同意'));
    expect(app.location, AppPaths.login);

    final next = ConsentStore(app.plainStore);
    await next.restore();
    expect(next.covers(termsVersionOf(app.brand)), isTrue);
  });

  testWidgets('declining explains and can be undone', (tester) async {
    final app = Harness(consented: false);
    await app.pumpApp(tester, at: AppPaths.register);
    expect(app.location, startsWith(AppPaths.consent));

    await tap(tester, find.text('不同意'));
    expect(find.text('温馨提示'), findsOneWidget);
    expect(find.text('退出应用'), findsOneWidget);
    expect(app.consent.accepted, isNull);

    await tap(tester, button('同意并继续'));
    expect(app.location, AppPaths.register);
  });

  testWidgets('where an app cannot close itself it says so', (tester) async {
    final app = Harness(consented: false);
    await app.pumpApp(tester);
    await tap(tester, find.text('不同意'));
    expect(find.text('退出应用'), findsNothing);
    expect(find.text('未同意前无法使用本应用，可直接关闭 App。'), findsOneWidget);
  }, variant: TargetPlatformVariant.only(TargetPlatform.iOS));

  testWidgets('switches the language', (tester) async {
    final app = Harness(consented: false);
    await app.pumpApp(tester);
    await tap(tester, find.text('English'));
    expect(find.text('Terms of Service and Privacy Policy'), findsOneWidget);
    await tap(tester, find.text('中文'));
    expect(find.text('服务协议和隐私政策'), findsOneWidget);
  });

  testWidgets('before consent only the brand is requested', (tester) async {
    final stub = HttpStub(
      (_) => jsonBody({
        'name': 'Server',
        'primary_color': '#3355AA',
        'dark_mode': 'light',
        'default_locale': 'zh-CN',
        'supported_locales': ['zh-CN'],
        'phone_calling_codes': ['+86'],
        'regions': <Object?>[],
        'terms_version': '1',
        'voice_clone_limit': 0,
        'features': <String>[],
      }),
    );
    final app = Harness(consented: false, http: stub);
    // Even with a session left from before.
    await app.signIn();
    await app.pumpApp(tester);
    // Not awaited: the request only advances while frames are pumped.
    unawaited(app.container.read(brandProvider.notifier).refresh());
    await tester.pumpAndSettle();
    expect(app.location, AppPaths.consent);
    expect(stub.requests.map((request) => request.path), ['/brand']);
  });

  for (final (version, asks) in [('2', true), ('1', false)]) {
    testWidgets('terms version $version asks again: $asks', (tester) async {
      final app = Harness(
        http: HttpStub(
          (request) => request.path == '/brand'
              ? jsonBody({
                  'name': '小伴',
                  'primary_color': '#3355AA',
                  'dark_mode': 'light',
                  'default_locale': 'zh-CN',
                  'supported_locales': ['zh-CN'],
                  'phone_calling_codes': ['+86'],
                  'regions': <Object?>[],
                  'terms_version': version,
                  'voice_clone_limit': 0,
                  // A new address alone is not new terms.
                  'terms_url': 'https://www.example.com/terms-2',
                  'features': ['sms_login'],
                })
              : problemBody(503, 'server.unavailable'),
        ),
      );
      await app.pumpApp(tester);
      expect(app.location, AppPaths.login);

      // Not awaited: the request only advances while frames are pumped.
      unawaited(app.container.read(brandProvider.notifier).refresh());
      await tester.pumpAndSettle();
      if (!asks) {
        expect(app.location, AppPaths.login);
        return;
      }
      expect(app.location, startsWith(AppPaths.consent));
      expect(find.text('条款已更新，请重新确认'), findsOneWidget);

      await tap(tester, button('同意'));
      expect(app.location, AppPaths.login);
      expect(app.consent.accepted, version);
    });
  }

  testWidgets('signing out keeps the consent', (tester) async {
    final app = Harness();
    await app.signIn();
    await app.pumpApp(tester);
    await app.session.end(SessionEnd.signedOut);
    await tester.pumpAndSettle();
    expect(app.location, AppPaths.login);
  });
}
