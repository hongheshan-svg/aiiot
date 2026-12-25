import 'dart:convert';

import 'package:aiiot_app/app/theme.dart';
import 'package:aiiot_app/core/api/api.dart';
import 'package:aiiot_app/core/brand/brand_config.dart';
import 'package:aiiot_app/core/brand/brand_controller.dart';
import 'package:aiiot_app/core/config/app_config.dart';
import 'package:aiiot_app/core/storage/key_value_store.dart';
import 'package:aiiot_app/core/theme/brand_palette.dart';
import 'package:aiiot_app/core/theme/tokens.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import '../support/harness.dart';
import '../support/http_stub.dart';

const _config = AppConfig(backend: Backend.http, appKey: 'k');

Map<String, Object?> _brand(String name, {List<String> features = const []}) =>
    {
      'name': name,
      'primary_color': '#3355AA',
      'dark_mode': 'dark',
      'default_locale': 'zh-CN',
      'supported_locales': ['zh-CN'],
      'phone_calling_codes': ['+86'],
      'regions': <Object?>[],
      'terms_version': '1',
      'voice_clone_limit': 0,
      'features': features,
    };

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  test('the first launch uses the bundled brand', () async {
    final brand = await loadInitialBrand(MemoryKeyValueStore(), _config);
    expect(brand.name, '小伴');
    expect(brand.has(BrandFeature.smsLogin), isTrue);
    expect(brand.has(BrandFeature.blufi), isFalse);
  });

  test('later launches use the cached brand of the same app key', () async {
    final store = MemoryKeyValueStore({
      'aiiot.brand.k': jsonEncode(_brand('Cached')),
      'aiiot.brand.other': jsonEncode(_brand('Other')),
    });
    expect((await loadInitialBrand(store, _config)).name, 'Cached');
    store.values['aiiot.brand.k'] = 'broken';
    expect((await loadInitialBrand(store, _config)).name, '小伴');
  });

  test('the server brand replaces the shown one and is cached', () async {
    final app = Harness(
      http: HttpStub(
        (_) => jsonBody(
          _brand('Server', features: ['blufi', 'custom_agents', 'hologram']),
        ),
      ),
    );
    final controller = app.container.read(brandProvider.notifier);
    await controller.refresh();
    final brand = app.container.read(brandProvider);
    expect(brand.name, 'Server');
    expect(brand.themeMode, ThemeMode.dark);
    expect(brand.features, {BrandFeature.blufi, BrandFeature.customAgents});
    final store = app.container.read(plainStoreProvider);
    expect(await store.read('aiiot.brand.test-key'), contains('Server'));
  });

  test('a failing refresh keeps the shown brand', () async {
    final app = Harness(
      http: HttpStub((_) => problemBody(503, 'server.unavailable')),
    );
    await app.container.read(brandProvider.notifier).refresh();
    expect(app.container.read(brandProvider).name, testBrand.name);
  });

  test('the default brand uses the values of the specification', () {
    final colors = AppColors.of(
      defaultPrimary,
      defaultSecondary,
      Brightness.light,
    );
    expect(colors.primaryTint, const Color(0xFFE6EEFF));
    expect(colors.tones[IconTone.blue]!.first, const Color(0xFF5B9BFF));
    expect(colors.tones[IconTone.purple]!.first, const Color(0xFF9D86FF));
    expect(colors.halos[AppHalo.violet]!.single.color, const Color(0xFFE4DBFF));
  });

  test('a brand drives the primary and accent colours', () {
    const primary = Color(0xFF1F7A6C);
    const secondary = Color(0xFFC2410C);
    final colors = AppColors.of(primary, secondary, Brightness.light);
    expect(colors.tones[IconTone.blue]!.last, primary);
    expect(colors.tones[IconTone.purple]!.last, secondary);
    expect(colors.accent, secondary);
    expect(colors.primaryTint, mix(primary, white, 0.88));
    expect(colors.tones[IconTone.green], isNotNull);
  });

  test('colours follow the brand and stay readable', () {
    for (final hex in [
      '#1F7A6C',
      '#FFD400',
      '#0B1D51',
      '#E91E63',
      // Neither white nor the ink reads on this one.
      '#7A7A7A',
    ]) {
      final brand = BrandConfig.fromBrand(
        Brand(
          name: 'x',
          primaryColor: hex,
          darkMode: DarkMode.system,
          features: const [],
          defaultLocale: 'zh-CN',
          supportedLocales: ['zh-CN'],
          phoneCallingCodes: ['+86'],
          regions: [],
          termsVersion: '1',
          voiceCloneLimit: 0,
        ),
      );
      for (final brightness in Brightness.values) {
        final colors = buildTheme(brand, brightness).extension<AppColors>()!;
        for (final (a, b) in [
          (colors.primary, colors.onPrimary),
          (colors.primaryText, colors.surface),
        ]) {
          expect(contrast(a, b), greaterThan(4.5), reason: '$hex $brightness');
        }
      }
    }
  });
}
