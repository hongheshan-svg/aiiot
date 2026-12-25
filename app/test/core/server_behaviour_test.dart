// How the app meets what the real server sends.

import 'package:aiiot_app/core/errors/api_exception.dart';
import 'package:aiiot_app/core/errors/error_messages.dart';
import 'package:aiiot_app/core/routing/app_paths.dart';
import 'package:aiiot_app/features/auth/presentation/calling_codes.dart';
import 'package:aiiot_app/modules/toy/toy_paths.dart';
import 'package:flutter_test/flutter_test.dart';

import '../support/harness.dart';

void main() {
  test('a refused call over an unencrypted link is told apart', () {
    String text(String code, String? detail) =>
        errorMessageFor(ApiException(code, detail: detail), language: 'en');
    final generic = text('device.service_failed', null);
    expect(
      text('device.service_failed', 'Failed (link_not_encrypted)'),
      contains("isn't encrypted"),
    );
    expect(text('device.service_failed', 'Failed (unsupported)'), generic);
    expect(text('server.internal', 'x (link_not_encrypted)'), isNot(generic));
  });

  test('only the calling codes of the brand are offered', () {
    expect(offeredCallingCodes(const []), callingCodes);
    expect(offeredCallingCodes(['+1', '+86']).map((c) => c.region), [
      'US',
      'CN',
    ]);
    expect(offeredCallingCodes(['+999']).single.code, '+999');
  });

  testWidgets('a new character follows the toy by default', (tester) async {
    final app = Harness();
    await app.signIn();
    await app.pumpApp(tester, at: ToyPaths.createAgent);
    expect(find.text('跟随设备'), findsOneWidget);
  });

  testWidgets('a new language is told to the server', (tester) async {
    final app = Harness();
    await app.signIn();
    await app.pumpApp(tester, at: AppPaths.settings);
    await tester.tap(find.text('English'));
    await tester.pumpAndSettle();
    expect(app.session.current!.user.locale, 'en');
  });
}
