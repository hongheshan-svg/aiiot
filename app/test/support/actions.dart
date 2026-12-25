import 'package:aiiot_app/core/widgets/cards.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

Finder button(String label) => find.widgetWithText(FilledButton, label);
Finder link(String label) => find.widgetWithText(TextButton, label);
Finder row(String title) => find.widgetWithText(ListRow, title);

/// The button of the open dialog, which may name the same action as the page.
Finder confirm(String label) => find.descendant(
  of: find.byType(Dialog),
  matching: find.widgetWithText(FilledButton, label),
);

bool enabled(WidgetTester tester, Finder finder) =>
    tester.widget<ButtonStyleButton>(finder).onPressed != null;

Future<void> tap(WidgetTester tester, Finder finder) async {
  await tester.ensureVisible(finder);
  await tester.pumpAndSettle();
  await tester.tap(finder);
  await tester.pumpAndSettle();
}

/// Lets a floating message run out, so no timer is left.
Future<void> expireMessages(WidgetTester tester) =>
    tester.pump(const Duration(seconds: 5));
