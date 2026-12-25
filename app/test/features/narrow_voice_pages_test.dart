import 'package:aiiot_app/core/fake/fake_seed.dart';
import 'package:aiiot_app/core/routing/app_paths.dart';
import 'package:aiiot_app/core/widgets/controls.dart';
import 'package:aiiot_app/modules/toy/toy_paths.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import '../support/actions.dart';
import '../support/harness.dart';
import '../support/recorder.dart';

void main() {
  testWidgets('the voice pages fit 320 points in English', (tester) async {
    final kit = RecordingKit();
    final app = Harness(
      locale: const Locale('en'),
      brand: voiceBrand(),
      overrides: kit.overrides,
    );
    await app.signIn();
    await app.pumpApp(tester);
    tester.view.physicalSize = const Size(320 * 3, 640 * 3);
    await tester.pumpAndSettle();

    Future<void> visit(String path) async {
      await app.goTo(tester, path);
      expect(tester.takeException(), isNull, reason: path);
      final list = find.byType(ListView);
      if (list.evaluate().isNotEmpty) {
        await tester.drag(list.last, const Offset(0, -900));
        await tester.pumpAndSettle();
        expect(tester.takeException(), isNull, reason: path);
      }
    }

    Future<void> check() async {
      await tester.scrollUntilVisible(
        find.byType(RoundCheck),
        200,
        scrollable: find
            .descendant(
              of: find.byType(ListView).last,
              matching: find.byType(Scrollable),
            )
            .first,
      );
      await tap(tester, find.byType(RoundCheck));
    }

    await visit(AppPaths.profile);
    await visit(ToyPaths.voices);
    await visit(ToyPaths.members);
    await visit(ToyPaths.member(FakeSeed.childMemberId));
    await visit(ToyPaths.voiceLock(FakeSeed.bearId));
    await visit(AppPaths.deviceFirmware(FakeSeed.bearId));
    await visit(AppPaths.device(FakeSeed.bearId));
    await app.goTo(tester, ToyPaths.createAgent);
    await tester.scrollUntilVisible(
      row('Voice'),
      200,
      scrollable: find.byType(Scrollable).first,
    );
    await tap(tester, row('Voice'));
    expect(tester.takeException(), isNull);

    await visit(ToyPaths.recordVoice);
    await tester.drag(find.byType(ListView).last, const Offset(0, 900));
    await tester.pumpAndSettle();
    await check();
    await tap(tester, button('Next'));
    await tap(tester, button('Start recording'));
    await kit.speak(tester, 12);
    expect(tester.takeException(), isNull);
    await tap(tester, button("I've finished"));
    expect(tester.takeException(), isNull);

    await visit(ToyPaths.enrolMember(FakeSeed.adultMemberId));
    await tester.drag(find.byType(ListView).last, const Offset(0, 900));
    await tester.pumpAndSettle();
    await check();
    await tap(tester, button('Agree and continue'));
    expect(tester.takeException(), isNull);
    for (var sentence = 0; sentence < 3; sentence++) {
      await tap(tester, button('Start recording'));
      await kit.speak(tester, 3);
      expect(tester.takeException(), isNull);
      await tap(tester, button("I've finished"));
    }
    expect(find.text('Voice enrolled'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });
}
