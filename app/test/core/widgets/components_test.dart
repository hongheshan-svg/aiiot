import 'dart:io';

import 'package:aiiot_app/app/theme.dart';
import 'package:aiiot_app/core/theme/tokens.dart';
import 'package:aiiot_app/core/widgets/app_icons.dart';
import 'package:aiiot_app/core/widgets/app_scaffold.dart';
import 'package:aiiot_app/core/widgets/buttons.dart';
import 'package:aiiot_app/core/widgets/cards.dart';
import 'package:aiiot_app/core/widgets/controls.dart';
import 'package:aiiot_app/core/widgets/inputs.dart';
import 'package:aiiot_app/core/widgets/legal_links.dart';
import 'package:aiiot_app/core/widgets/message_view.dart';
import 'package:aiiot_app/core/widgets/overlays.dart';
import 'package:flutter_svg/flutter_svg.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import '../../support/harness.dart';

Future<BuildContext> pump(
  WidgetTester tester,
  Widget child, {
  Brightness brightness = Brightness.light,
}) async {
  await tester.pumpWidget(
    MaterialApp(
      theme: buildTheme(testBrand, brightness),
      locale: const Locale('zh', 'CN'),
      supportedLocales: const [Locale('zh', 'CN'), Locale('en')],
      localizationsDelegates: GlobalMaterialLocalizations.delegates,
      home: Scaffold(body: Center(child: child)),
    ),
  );
  return tester.element(find.byWidget(child));
}

void main() {
  test('every icon of the set has its file', () {
    for (final icon in AppIcons.values) {
      if (icon.material == null) {
        expect(File(icon.asset).existsSync(), isTrue, reason: icon.asset);
      }
    }
    expect(
      Directory('assets/icons').listSync(),
      hasLength(AppIcons.values.where((icon) => icon.material == null).length),
    );
  });

  testWidgets('icons are tinted and mirror where directional', (tester) async {
    await pump(
      tester,
      const Row(
        children: [
          AppIcon(AppIcons.back, color: Color(0xFF102030)),
          AppIcon(AppIcons.home),
          AppIcon(AppIcons.plug),
        ],
      ),
    );
    final [back, home] = tester
        .widgetList<SvgPicture>(find.byType(SvgPicture))
        .toList();
    expect(
      back.colorFilter,
      const ColorFilter.mode(Color(0xFF102030), BlendMode.srcIn),
    );
    expect(back.matchTextDirection, isTrue);
    expect(home.matchTextDirection, isFalse);
    expect(find.byType(Icon), findsOneWidget);
  });

  testWidgets('a button stretches, greys out and shows progress', (
    tester,
  ) async {
    var taps = 0;
    final context = await pump(
      tester,
      AppButton(label: 'Go', onPressed: () => taps++),
    );
    expect(tester.getSize(find.byType(FilledButton)), const Size(800, 52));
    await tester.tap(find.text('Go'));
    expect(taps, 1);

    Color? fill() => tester
        .widget<Material>(
          find.descendant(
            of: find.byType(FilledButton),
            matching: find.byType(Material),
          ),
        )
        .color;

    await pump(tester, const AppButton(label: 'Go', onPressed: null));
    await tester.pumpAndSettle();
    expect(fill(), context.colors.disabledFill);

    await pump(
      tester,
      AppButton(label: 'Go', busy: true, onPressed: () => taps++),
    );
    await tester.pump(const Duration(seconds: 1));
    expect(find.text('Go'), findsNothing);
    expect(find.byType(CircularProgressIndicator), findsOneWidget);
    expect(fill(), context.colors.primary);
    await tester.tap(find.byType(FilledButton));
    expect(taps, 1);
  });

  testWidgets('a pressed control shrinks', (tester) async {
    await pump(tester, AppButton(label: 'Go', onPressed: () {}));
    final gesture = await tester.startGesture(
      tester.getCenter(find.text('Go')),
    );
    await tester.pump();
    expect(
      tester.widget<AnimatedScale>(find.byType(AnimatedScale)).scale,
      AppMotion.pressedScale,
    );
    await gesture.up();
    await tester.pumpAndSettle();
    expect(tester.widget<AnimatedScale>(find.byType(AnimatedScale)).scale, 1);
  });

  testWidgets('rows show what fits their kind', (tester) async {
    await pump(
      tester,
      GroupCard(
        children: [
          ListRow(title: 'opens', value: 'now', onTap: () {}),
          ListRow(title: 'chosen', selected: true, onTap: () {}),
          ListRow(title: 'other', selected: false, onTap: () {}),
          const ListRow(title: 'fact', value: '1'),
        ],
      ),
    );
    Finder inRow(String title, AppIcons icon) => find.descendant(
      of: find.widgetWithText(ListRow, title),
      matching: find.byWidgetPredicate(
        (widget) => widget is AppIcon && widget.icon == icon,
      ),
    );
    expect(inRow('opens', AppIcons.next), findsOneWidget);
    expect(inRow('chosen', AppIcons.check), findsOneWidget);
    expect(inRow('chosen', AppIcons.next), findsNothing);
    expect(inRow('other', AppIcons.check), findsNothing);
    expect(inRow('fact', AppIcons.next), findsNothing);
    expect(find.byType(Divider), findsNWidgets(3));
  });

  testWidgets('the segmented control reports the choice', (tester) async {
    String? chosen;
    await pump(
      tester,
      SegmentedControl<String>(
        segments: const {'a': 'First', 'b': 'Second'},
        selected: 'a',
        onChanged: (value) => chosen = value,
      ),
    );
    await tester.tap(find.text('Second'));
    expect(chosen, 'b');
  });

  testWidgets('switch and ticks toggle', (tester) async {
    final changes = <bool>[];
    await pump(
      tester,
      Column(
        children: [
          AppSwitch(value: false, onChanged: changes.add),
          const AppSwitch(value: true, onChanged: null),
          AppCheckbox(value: true, onChanged: changes.add, semanticLabel: 'a'),
          RoundCheck(value: false, onChanged: changes.add),
        ],
      ),
    );
    await tester.tap(find.byType(AppSwitch).first);
    await tester.tap(find.byType(AppSwitch).last);
    await tester.tap(find.byType(AppCheckbox));
    await tester.tap(find.byType(RoundCheck));
    expect(changes, [true, false, true]);
  });

  testWidgets('the slider reports only on release', (tester) async {
    final changes = <double>[];
    await pump(tester, AppSlider(value: 50, onChangeEnd: changes.add));
    final gesture = await tester.startGesture(
      tester.getCenter(find.byType(Slider)),
    );
    await gesture.moveBy(const Offset(100, 0));
    await tester.pump();
    expect(changes, isEmpty);
    await gesture.up();
    await tester.pumpAndSettle();
    expect(changes.single, greaterThan(50));

    // An unknown value has no knob and can still be set.
    await pump(tester, AppSlider(value: null, onChangeEnd: changes.add));
    await tester.tap(find.byType(Slider));
    await tester.pumpAndSettle();
    expect(changes, hasLength(2));

    await pump(tester, const AppSlider(value: null, onChangeEnd: null));
    expect(tester.widget<Slider>(find.byType(Slider)).onChanged, isNull);
  });

  testWidgets('a password can be revealed', (tester) async {
    await pump(
      tester,
      FormCard(
        children: [
          PasswordInputRow(controller: TextEditingController(), hint: 'pw'),
        ],
      ),
    );
    bool hidden() =>
        tester.widget<TextField>(find.byType(TextField)).obscureText;
    expect(hidden(), isTrue);
    await tester.tap(find.text('显示'));
    await tester.pump();
    expect(hidden(), isFalse);
  });

  test('full-width input becomes half-width', () {
    expect(toHalfWidth('ａＢ１２－３\u3000４'), 'aB12-3 4');
  });

  testWidgets('a new message replaces the old one and goes away', (
    tester,
  ) async {
    final context = await pump(tester, const SizedBox());
    showMessage(context, 'first');
    await tester.pump();
    showMessage(context, 'second');
    await tester.pump();
    expect(find.text('first'), findsNothing);
    expect(find.text('second'), findsOneWidget);
    await tester.pump(const Duration(milliseconds: 2300));
    expect(find.text('second'), findsNothing);

    // A long one stays longer.
    final long = 'x' * 31;
    showMessage(context, long);
    await tester.pump();
    await tester.pump(const Duration(seconds: 3));
    expect(find.text(long), findsOneWidget);
    await tester.pump(const Duration(seconds: 1));
    expect(find.text(long), findsNothing);
  });

  testWidgets('a message floats above a sheet', (tester) async {
    final context = await pump(tester, const SizedBox());
    final closed = showAppSheet<void>(
      context,
      title: 'More',
      builder: (context) =>
          ListRow(title: 'say', onTap: () => showMessage(context, 'said')),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('say'));
    await tester.pumpAndSettle();
    expect(find.text('said').hitTestable(at: Alignment.center), findsNothing);
    expect(find.text('said'), findsOneWidget);
    await tester.pump(const Duration(seconds: 3));
    Navigator.of(tester.element(find.text('More'))).pop();
    await tester.pumpAndSettle();
    await closed;
  });

  testWidgets('a confirmation answers', (tester) async {
    final context = await pump(tester, const SizedBox());
    final yes = showConfirmDialog(
      context,
      title: 'Delete?',
      confirmLabel: 'Delete',
      destructive: true,
    );
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(FilledButton, 'Delete'));
    await tester.pumpAndSettle();
    expect(await yes, isTrue);

    final no = showConfirmDialog(context, title: 'Delete?');
    await tester.pumpAndSettle();
    await tester.tap(find.text('取消'));
    await tester.pumpAndSettle();
    expect(await no, isFalse);
  });

  testWidgets('states, headers and notices render in both modes', (
    tester,
  ) async {
    for (final brightness in Brightness.values) {
      var taps = 0;
      await pump(
        tester,
        ListView(
          key: ValueKey(brightness),
          children: [
            const SubPageBar(title: 'Title', subtitle: 'below'),
            const TabHeader(title: 'Me', overline: 'today'),
            SectionHeader('Part', actionLabel: 'all', onAction: () => taps++),
            const StepBars(current: 2, total: 4),
            const NumberedList(['one', 'two']),
            const UserAvatar(name: '小满'),
            const UserAvatar(),
            NoticeCard(
              title: 'Care',
              message: 'more',
              actionLabel: 'ok',
              onAction: () => taps++,
            ),
            RetryBanner(onTap: () => taps++),
            ErrorView(onRetry: () => taps++),
          ],
        ),
        brightness: brightness,
      );
      await tester.pumpAndSettle();
      expect(find.text('小'), findsOneWidget);
      expect(find.text('第 2 步，共 4 步'), findsOneWidget);
      for (final label in ['all', 'ok', '重试']) {
        await tester.scrollUntilVisible(find.text(label), 100);
        await tester.ensureVisible(find.text(label));
        await tester.pumpAndSettle();
        await tester.tap(find.text(label));
        await tester.pumpAndSettle();
      }
      expect(taps, 3, reason: '$brightness');
      expect(tester.takeException(), isNull);
    }
  });

  testWidgets('the agreement checkbox is a node apart from its links', (
    tester,
  ) async {
    final app = Harness();
    final semantics = tester.ensureSemantics();
    var agreed = false;
    await pump(
      tester,
      app.scope(
        Column(
          children: [
            AgreementRow(agreed: false, onChanged: (value) => agreed = value),
            TextButton(onPressed: () {}, child: const Text('below')),
          ],
        ),
      ),
    );

    final box = tester.getSemantics(find.byType(AppCheckbox));
    expect(box.childrenCount, 0);
    expect(box.rect.size, const Size(40, 40));
    for (final label in ['服务协议', '隐私政策']) {
      expect(find.semantics.byLabel(label), findsOne, reason: label);
    }
    await tester.tap(find.byType(AppCheckbox));
    expect(agreed, isTrue);
    semantics.dispose();
  });
}
