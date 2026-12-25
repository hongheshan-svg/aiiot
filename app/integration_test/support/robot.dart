// How the suite uses the app: finding, tapping, typing, waiting on conditions,
// screenshots, and the flows with their results. Nothing waits a fixed time for
// something to happen.

import 'dart:async';

import 'package:aiiot_app/app/app.dart';
import 'package:aiiot_app/app/router.dart';
import 'package:aiiot_app/core/preferences/app_preferences.dart';
import 'package:aiiot_app/core/widgets/app_scaffold.dart';
import 'package:aiiot_app/core/widgets/inputs.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import 'helper.dart';

Finder byKey(String key) => find.byKey(ValueKey<String>(key));

class Robot {
  Robot(this.tester, this.helper);

  final WidgetTester tester;
  final Helper helper;

  /// What Flutter reported since the current flow began.
  final errors = <String>[];

  ProviderContainer get app => ProviderScope.containerOf(
    tester.element(find.byType(AiiotApp)),
    listen: false,
  );

  /// The page on top.
  String get location => app.read(routerProvider).state.matchedLocation;

  /// For the catalogues of the app's own texts.
  BuildContext get context => tester.element(find.byType(AppScaffold).last);

  Future<void> pump([int milliseconds = 100]) =>
      tester.pump(Duration(milliseconds: milliseconds));

  /// Until nothing moves, or a second and a half for what never stops.
  Future<void> settle() async {
    for (var i = 0; i < 15; i++) {
      await pump();
      if (i > 2 && !tester.binding.hasScheduledFrame) return;
    }
  }

  /// Waits until [probe] answers something other than null or false.
  Future<T> until<T>(
    String what,
    FutureOr<T?> Function() probe, {
    Duration timeout = const Duration(seconds: 30),
  }) async {
    final end = DateTime.now().add(timeout);
    for (;;) {
      final value = await probe();
      if (value != null && value != false) return value;
      if (DateTime.now().isAfter(end)) fail('Timed out waiting for $what');
      await pump();
    }
  }

  Future<void> see(Finder finder, {String? what}) =>
      until(what ?? '$finder', () => finder.evaluate().isNotEmpty);

  Future<void> gone(Finder finder, {String? what}) =>
      until(what ?? '$finder to go', () => finder.evaluate().isEmpty);

  Future<void> at(String path) async {
    await until('the page $path, on $location', () => location == path);
    await settle();
  }

  /// Scrolls the page until [finder] is built and on screen.
  Future<void> reveal(Finder finder) async {
    final scrollable = find
        .byWidgetPredicate(
          (w) => w is Scrollable && w.axisDirection == AxisDirection.down,
        )
        .hitTestable();
    for (var i = 0; i < 12 && finder.evaluate().isEmpty; i++) {
      // A moment for what is still loading, then look further down.
      await pump(300);
      if (finder.evaluate().isEmpty && scrollable.evaluate().isNotEmpty) {
        await tester.drag(scrollable.first, const Offset(0, -250));
        await settle();
      }
    }
    await see(finder);
    await tester.ensureVisible(finder);
    await settle();
  }

  Future<void> tap(Finder finder) async {
    await reveal(finder);
    await tester.tap(finder);
    await settle();
  }

  Future<void> tapKey(String key) => tap(byKey(key));

  double get keyboard =>
      tester.view.viewInsets.bottom / tester.view.devicePixelRatio;

  /// Fails when [finder] is behind the keyboard or off the screen.
  void expectVisible(Finder finder, String what) {
    final size = tester.view.physicalSize / tester.view.devicePixelRatio;
    final rect = tester.getRect(finder);
    expect(
      rect.bottom <= size.height - keyboard + 0.5 && rect.top >= 0,
      isTrue,
      reason:
          '$what is covered: $rect, screen ${size.height}, keyboard $keyboard',
    );
  }

  Finder editable(String key) =>
      find.descendant(of: byKey(key), matching: find.byType(EditableText));

  /// Taps the field, which brings up the phone's keyboard, and types.
  Future<void> type(String key, String text) async {
    final field = editable(key);
    await reveal(field);
    await tester.tap(field);
    await until('the keyboard for $key', () => keyboard > 0);
    // The page makes room and scrolls the field into what is left.
    await settle();
    expectVisible(field, 'the field $key');
    await tester.enterText(field, text);
    await settle();
  }

  Future<void> closeKeyboard() async {
    FocusManager.instance.primaryFocus?.unfocus();
    await until('the keyboard to close', () => keyboard == 0);
    await settle();
  }

  /// The phone's back key; closes the keyboard first when it is open.
  Future<void> back() async {
    if (keyboard > 0) await closeKeyboard();
    expect(await helper.back(), isTrue, reason: 'the app is not in front');
    await pump(300);
    await settle();
  }

  /// The error line of a form.
  String? get formError {
    final text = find.descendant(
      of: find.byType(FormErrorText),
      matching: find.byType(Text),
    );
    return text.evaluate().isEmpty
        ? null
        : tester.widget<Text>(text.first).data;
  }

  Future<void> seeText(String text) => see(find.text(text), what: '"$text"');

  /// The screen in Chinese and light, then in English and dark.
  Future<void> shot(String screen) async {
    final preferences = app.read(appPreferencesProvider.notifier);
    final language = app.read(appPreferencesProvider).languageCode;
    for (final (variant, code, brightness) in [
      ('zh-light', 'zh', Brightness.light),
      ('en-dark', 'en', Brightness.dark),
    ]) {
      tester.platformDispatcher.platformBrightnessTestValue = brightness;
      await preferences.setLanguage(code);
      await pump(350);
      await settle();
      final top = tester.view.padding.top.round();
      await helper.screenshot(screen, variant, top);
    }
    tester.platformDispatcher.platformBrightnessTestValue = Brightness.light;
    await preferences.setLanguage(language);
    await pump(350);
    await settle();
  }

  /// One flow: its own result, whatever happens to the others.
  Future<void> flow(String name, Future<void> Function() body) async {
    final watch = Stopwatch()..start();
    errors.clear();
    var ok = true;
    try {
      await body();
      await settle();
    } catch (error, stack) {
      ok = false;
      errors.add('$error'.trim());
      debugPrint('$name: $error\n$stack');
    }
    for (var error = tester.takeException(); error != null;) {
      errors.add('$error');
      error = tester.takeException();
    }
    ok = ok && errors.isEmpty;
    if (!ok) {
      await helper.screenshot(
        'failed-${name.replaceAll(RegExp('[^a-z0-9]+'), '-')}',
        'as-is',
        tester.view.padding.top.round(),
      );
    }
    await helper.flow(
      name,
      ok: ok,
      took: watch.elapsed,
      errors: [for (final error in errors.take(4)) _short(error)],
    );
    if (!ok) await _recover();
  }

  String _short(String error) => error.length > 900
      ? '${error.substring(0, 900)}…'
      : error.replaceAll('\n\n', '\n');

  /// Back to the first page, so the next flow can start.
  Future<void> _recover() async {
    try {
      FocusManager.instance.primaryFocus?.unfocus();
      final router = app.read(routerProvider);
      // Popping the last page would leave the app.
      for (var i = 0; i < 4 && router.canPop(); i++) {
        await tester.binding.handlePopRoute();
        await pump(300);
      }
      router.go('/devices');
      await settle();
    } catch (error) {
      debugPrint('Could not get back to the first page: $error');
    }
    while (tester.takeException() != null) {}
  }

  /// A check that fails because of a known fault of the server or the
  /// contract. The flow fails when it starts to pass, so the mark is removed.
  Future<void> expectedFailure(
    String reason,
    Future<void> Function() check,
  ) async {
    try {
      await check();
    } on TestFailure {
      await helper.expectedFailure(reason);
      return;
    } on Exception {
      await helper.expectedFailure(reason);
      return;
    }
    fail('Passed although expected to fail: $reason');
  }
}
