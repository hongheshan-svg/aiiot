import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../core/brand/brand_controller.dart';
import '../core/i18n/locales.dart';
import '../core/preferences/app_preferences.dart';
import 'push_host.dart';
import 'router.dart';
import 'theme.dart';

class AiiotApp extends ConsumerStatefulWidget {
  const AiiotApp({super.key});

  @override
  ConsumerState<AiiotApp> createState() => _AiiotAppState();
}

class _AiiotAppState extends ConsumerState<AiiotApp>
    with WidgetsBindingObserver {
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    super.dispose();
  }

  @override
  void didChangeLocales(List<Locale>? locales) =>
      ref.invalidate(platformLocaleProvider);

  @override
  Widget build(BuildContext context) {
    final brand = ref.watch(brandProvider);
    return MaterialApp.router(
      title: brand.name,
      debugShowCheckedModeBanner: false,
      theme: buildTheme(brand, Brightness.light),
      darkTheme: buildTheme(brand, Brightness.dark),
      themeMode: ref.watch(appPreferencesProvider).themeMode ?? brand.themeMode,
      locale: ref.watch(effectiveLocaleProvider),
      supportedLocales: supportedLocales,
      localizationsDelegates: GlobalMaterialLocalizations.delegates,
      routerConfig: ref.watch(routerProvider),
      builder: (context, child) => PushHost(child: child!),
    );
  }
}
