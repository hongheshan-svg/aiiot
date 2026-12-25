import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart' show rootBundle;
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../api/api.dart';
import '../api/api_providers.dart';
import '../api/http_call.dart';
import '../config/app_config.dart';
import '../fake/fake_client.dart';
import '../storage/key_value_store.dart';
import 'brand_config.dart';

const _bundledBrand = 'assets/brand/default.json';

Future<Brand> loadBundledBrand() async => Brand.fromJson(
  jsonDecode(await rootBundle.loadString(_bundledBrand))
      as Map<String, dynamic>,
);

abstract interface class BrandRepository {
  Future<Brand> fetch();
}

class HttpBrandRepository implements BrandRepository {
  const HttpBrandRepository(this._api);

  final AppApi _api;

  @override
  Future<Brand> fetch() => httpCall(_api.brand.getBrand);
}

class FakeBrandRepository implements BrandRepository {
  const FakeBrandRepository(this._client);

  final FakeClient _client;

  @override
  Future<Brand> fetch() => _client.anonymous((backend) async {
    final bundled = await loadBundledBrand();
    // The bundled brand is also what a release starts with, so the demo's
    // voice features are added here rather than there.
    return bundled.copyWith(
      features: [
        ...bundled.features,
        if (backend.voiceClone) BrandFeature.voiceClone.wireName,
        if (backend.voiceprint) BrandFeature.voiceprint.wireName,
      ],
      voiceCloneLimit: backend.voiceClone ? backend.voiceCloneLimit : 0,
    );
  });
}

final brandRepositoryProvider = Provider<BrandRepository>(
  (ref) => selectBackend(
    ref,
    fake: FakeBrandRepository.new,
    http: HttpBrandRepository.new,
  ),
);

/// The brand to start with. `bootstrap` overrides it with the result of
/// [loadInitialBrand].
final initialBrandProvider = Provider<BrandConfig>(
  (ref) => throw StateError('initialBrandProvider must be overridden'),
);

/// Cached per app key, so that builds of two brands never mix.
String _cacheKey(AppConfig config) => 'aiiot.brand.${config.appKey}';

/// The brand cached by the last launch, else the bundled one.
Future<BrandConfig> loadInitialBrand(
  KeyValueStore store,
  AppConfig config,
) async {
  try {
    final raw = await store.read(_cacheKey(config));
    if (raw != null) {
      return BrandConfig.fromBrand(
        Brand.fromJson(jsonDecode(raw) as Map<String, dynamic>),
      );
    }
  } catch (error) {
    debugPrint('Ignoring the cached brand: ${error.runtimeType}');
  }
  return BrandConfig.fromBrand(await loadBundledBrand());
}

class BrandController extends Notifier<BrandConfig> {
  @override
  BrandConfig build() => ref.watch(initialBrandProvider);

  /// Fetches the current brand. On failure the shown one stays.
  Future<void> refresh() async {
    try {
      final brand = await ref.read(brandRepositoryProvider).fetch();
      if (!ref.mounted) return;
      state = BrandConfig.fromBrand(brand);
      await ref
          .read(plainStoreProvider)
          .write(
            _cacheKey(ref.read(appConfigProvider)),
            jsonEncode(brand.toJson()),
          );
    } on Exception catch (error) {
      debugPrint('Brand refresh failed: $error');
    }
  }
}

final brandProvider = NotifierProvider<BrandController, BrandConfig>(
  BrandController.new,
);
