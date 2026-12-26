import 'dart:async';

import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../core/brand/brand_controller.dart';
import '../core/config/app_config.dart';
import '../core/consent/consent_store.dart';
import '../core/modules/module_guard.dart';
import '../core/preferences/app_preferences.dart';
import '../core/session/session_store.dart';
import '../core/storage/key_value_store.dart';
import 'app.dart';
import 'modules.dart';
import 'push.dart';

/// Restores what earlier launches saved, so the first frame already has the
/// right brand, language and page. Nothing here waits for the network.
Future<void> bootstrap() async {
  WidgetsFlutterBinding.ensureInitialized();
  installModuleErrorWidget();
  await SystemChrome.setPreferredOrientations([DeviceOrientation.portraitUp]);
  final config = AppConfig.fromEnvironment();
  final plainStore = PlainKeyValueStore();
  final brand = await loadInitialBrand(plainStore, config);

  final container = ProviderContainer(
    overrides: [
      appConfigProvider.overrideWithValue(config),
      plainStoreProvider.overrideWithValue(plainStore),
      initialBrandProvider.overrideWithValue(brand),
      modulesOverride(),
      pushOverride(),
    ],
    // Pages offer a retry button; silent retries would hide errors.
    retry: (_, _) => null,
  );
  await container.read(consentStoreProvider).restore();
  await container.read(sessionStoreProvider).restore();
  try {
    await container.read(appPreferencesProvider.notifier).restore();
  } catch (error) {
    debugPrint('Ignoring stored preferences: ${error.runtimeType}');
  }

  runApp(
    UncontrolledProviderScope(container: container, child: const AiiotApp()),
  );
  unawaited(container.read(brandProvider.notifier).refresh());
}
