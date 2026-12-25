import 'package:aiiot_app/app/app.dart';
import 'package:aiiot_app/app/router.dart';
import 'package:aiiot_app/core/api/api.dart';
import 'package:aiiot_app/core/api/api_providers.dart';
import 'package:aiiot_app/core/brand/brand_config.dart';
import 'package:aiiot_app/core/brand/brand_controller.dart';
import 'package:aiiot_app/core/config/app_config.dart';
import 'package:aiiot_app/core/fake/fake_backend.dart';
import 'package:aiiot_app/core/fake/fake_client.dart';
import 'package:aiiot_app/core/preferences/app_preferences.dart';
import 'package:aiiot_app/core/session/session_store.dart';
import 'package:aiiot_app/core/storage/key_value_store.dart';
import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

const testBrand = BrandConfig(
  name: '小伴',
  primaryColor: Color(0xFF1F7A6C),
  secondaryColor: Color(0xFFF2A541),
  themeMode: ThemeMode.light,
  features: {BrandFeature.smsLogin, BrandFeature.emailLogin},
);

/// The app's providers over the fake backend, without latency and with a clock
/// the test controls.
class Harness {
  Harness({
    this.locale = const Locale('zh', 'CN'),
    this.brand = testBrand,
    MemoryKeyValueStore? secureStore,
    HttpClientAdapter? http,
  }) : secureStore = secureStore ?? MemoryKeyValueStore() {
    server = FakeServer(FakeBackend(now: () => now), latency: Duration.zero);
    container = ProviderContainer(
      overrides: [
        appConfigProvider.overrideWithValue(
          AppConfig(
            backend: http == null ? Backend.fake : Backend.http,
            apiBaseUrl: 'https://api.test',
            appKey: 'test-key',
          ),
        ),
        httpClientAdapterProvider.overrideWithValue(http),
        secureStoreProvider.overrideWithValue(this.secureStore),
        plainStoreProvider.overrideWithValue(MemoryKeyValueStore()),
        platformLocaleProvider.overrideWithValue(locale),
        initialBrandProvider.overrideWithValue(brand),
        fakeServerProvider.overrideWithValue(server),
      ],
      retry: (_, _) => null,
    );
    addTearDown(container.dispose);
  }

  DateTime now = DateTime.now().toUtc();
  final Locale locale;
  final BrandConfig brand;
  final MemoryKeyValueStore secureStore;
  late final FakeServer server;
  late final ProviderContainer container;

  FakeBackend get backend => server.backend;
  SessionStore get session => container.read(sessionStoreProvider);

  /// Signs in without going through the pages. The demo user has two toys.
  Future<void> signIn({String phone = FakeBackend.demoPhone}) => session.save(
    Session.fromTokens(backend.loginWithSms(phone, FakeBackend.smsCode)),
  );

  /// Shows the whole app on a phone-sized screen.
  Future<void> pumpApp(WidgetTester tester, {String? at}) async {
    tester.view
      ..physicalSize = const Size(1170, 2532)
      ..devicePixelRatio = 3;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(
      UncontrolledProviderScope(container: container, child: const AiiotApp()),
    );
    await tester.pumpAndSettle();
    if (at != null) await goTo(tester, at);
  }

  Future<void> goTo(WidgetTester tester, String location) async {
    container.read(routerProvider).go(location);
    await tester.pumpAndSettle();
  }

  String get location => container.read(routerProvider).state.uri.toString();
}

/// Matches an [ApiException] with [code].
Matcher throwsCode(ErrorCode code) =>
    throwsA(isA<ApiException>().having((e) => e.code, 'code', code.toJson()));

/// Declares one test per entry: starting at [from], tapping the texts in turn
/// must lead to the location that is the entry's key.
void testNavigation(String from, Map<String, List<String>> taps) {
  for (final MapEntry(key: path, value: labels) in taps.entries) {
    testWidgets('$path is reachable by tapping', (tester) async {
      final app = Harness();
      await app.signIn();
      await app.pumpApp(tester, at: from);
      for (final label in labels) {
        await tester.ensureVisible(find.text(label).last);
        await tester.tap(find.text(label).last);
        await tester.pumpAndSettle();
      }
      expect(app.location, path);
    });
  }
}
