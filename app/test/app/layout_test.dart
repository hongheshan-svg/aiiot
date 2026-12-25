// The narrow layout in the longer language and the mirrored direction.

import 'package:aiiot_app/core/i18n/locales.dart';
import 'package:aiiot_app/core/routing/app_paths.dart';
import 'package:aiiot_app/core/widgets/app_scaffold.dart';
import 'package:aiiot_app/core/widgets/language_switch.dart';
import 'package:aiiot_app/modules/toy/toy_paths.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import '../support/harness.dart';

void main() {
  Future<void> narrow(WidgetTester tester, Harness app, {String? at}) async {
    await app.pumpApp(tester, at: at);
    tester.view.physicalSize = const Size(320 * 3, 640 * 3);
    await tester.pumpAndSettle();
  }

  testWidgets('English fits a narrow screen', (tester) async {
    final app = Harness(locale: const Locale('en'), consented: false);
    await narrow(tester, app);
    expect(tester.takeException(), isNull);
    await tester.tap(find.text('Disagree'));
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
    await tester.tap(find.text('Agree and continue'));
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);

    await app.goTo(tester, AppPaths.register);
    expect(tester.takeException(), isNull);

    await app.signIn();
    for (final path in [AppPaths.devices, AppPaths.profile, ToyPaths.agents]) {
      await app.goTo(tester, path);
      expect(tester.takeException(), isNull, reason: path);
    }
    await app.goTo(tester, AppPaths.bindDevice);
    for (final label in ['Next', 'Enter the code']) {
      await tester.tap(find.widgetWithText(FilledButton, label));
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull, reason: label);
    }
  });

  testWidgets('right-to-left mirrors the page', (tester) async {
    await tester.pumpWidget(const SizedBox());
    final app = Harness();
    await app.signIn();
    await app.pumpApp(tester, at: AppPaths.settings);
    final bar = find.byType(SubPageBar);
    final back = find.byType(BackCircleButton);
    expect(tester.getCenter(back).dx, lessThan(tester.getCenter(bar).dx));

    await tester.pumpWidget(
      Directionality(
        textDirection: TextDirection.rtl,
        child: MaterialApp(
          theme: Theme.of(tester.element(bar)),
          supportedLocales: supportedLocales,
          localizationsDelegates: GlobalMaterialLocalizations.delegates,
          builder: (context, child) =>
              Directionality(textDirection: TextDirection.rtl, child: child!),
          home: const Scaffold(body: SubPageBar(title: 'x')),
        ),
      ),
    );
    await tester.pumpAndSettle();
    expect(tester.getCenter(back).dx, greaterThan(tester.getCenter(bar).dx));
  });

  testWidgets('a third language turns the switch into a list', (tester) async {
    final app = Harness();
    await app.pumpApp(tester);
    expect(find.text('English'), findsOneWidget);

    final context = tester.element(find.text('English'));
    final theme = Theme.of(context);
    await tester.pumpWidget(
      app.scope(
        MaterialApp(
          theme: theme,
          locale: const Locale('zh', 'CN'),
          supportedLocales: supportedLocales,
          localizationsDelegates: GlobalMaterialLocalizations.delegates,
          home: const Scaffold(
            body: LanguageSwitch(
              languages: [...appLocales, AppLocale(Locale('ja'), '日本語')],
            ),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('中文'));
    await tester.pumpAndSettle();
    expect(find.text('日本語'), findsOneWidget);
    expect(find.text('English'), findsOneWidget);
  });
}
