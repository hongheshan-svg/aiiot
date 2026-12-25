import 'dart:convert';

import 'package:aiiot_app/app/theme.dart';
import 'package:aiiot_app/core/api/api.dart';
import 'package:aiiot_app/core/brand/brand_config.dart';
import 'package:aiiot_app/core/brand/brand_controller.dart';
import 'package:aiiot_app/core/config/app_config.dart';
import 'package:aiiot_app/core/storage/key_value_store.dart';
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
        (_) => jsonBody(_brand('Server', features: ['blufi', 'hologram'])),
      ),
    );
    final controller = app.container.read(brandProvider.notifier);
    await controller.refresh();
    final brand = app.container.read(brandProvider);
    expect(brand.name, 'Server');
    expect(brand.themeMode, ThemeMode.dark);
    expect(brand.features, {BrandFeature.blufi});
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

  test('colours follow the brand and stay readable', () {
    double contrast(Color a, Color b) {
      final [low, high] = [a.computeLuminance(), b.computeLuminance()]..sort();
      return (high + 0.05) / (low + 0.05);
    }

    for (final hex in ['#1F7A6C', '#FFD400', '#0B1D51', '#E91E63']) {
      final brand = BrandConfig.fromBrand(
        Brand(
          name: 'x',
          primaryColor: hex,
          darkMode: DarkMode.system,
          features: const [],
        ),
      );
      for (final brightness in Brightness.values) {
        final colors = buildTheme(brand, brightness).colorScheme;
        expect(
          contrast(colors.primary, colors.onPrimary),
          greaterThan(4.5),
          reason: '$hex $brightness',
        );
      }
    }
  });
}
