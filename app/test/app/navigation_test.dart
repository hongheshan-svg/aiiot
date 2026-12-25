import 'package:aiiot_app/core/fake/fake_seed.dart';
import 'package:aiiot_app/core/routing/app_paths.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import '../support/harness.dart';

void main() {
  final bear = AppPaths.device(FakeSeed.bearId);

  // How each page is reached by tapping is tested by the feature owning it.
  final session = AppPaths.sessionMessages(
    FakeSeed.bearId,
    '0193f9a0-2000-7000-8000-000000000001',
  );
  for (final path in [
    AppPaths.devices,
    AppPaths.bindDevice,
    bear,
    AppPaths.deviceServices(FakeSeed.bearId),
    AppPaths.deviceFirmware(FakeSeed.bearId),
    AppPaths.deviceSessions(FakeSeed.bearId),
    session,
    AppPaths.agents,
    AppPaths.createAgent,
    AppPaths.pickVoice,
    AppPaths.agent(FakeSeed.explorerId),
    AppPaths.editAgent(FakeSeed.explorerId),
    AppPaths.profile,
    AppPaths.editProfile,
    AppPaths.settings,
    AppPaths.deleteAccount,
    AppPaths.legal,
    AppPaths.provisioning,
  ]) {
    testWidgets('$path has a page', (tester) async {
      final app = Harness();
      await app.signIn();
      await app.pumpApp(tester, at: path);
      expect(app.location, path);
      expect(find.text('找不到这个页面'), findsNothing);
      expect(find.byType(Scaffold), findsWidgets);
    });
  }

  testWidgets('back from a deep link climbs to the tab', (tester) async {
    final app = Harness();
    await app.signIn();
    await app.pumpApp(tester, at: AppPaths.deviceSessions(FakeSeed.bearId));
    await tester.tap(find.byType(BackButton));
    await tester.pumpAndSettle();
    expect(app.location, bear);
    await tester.tap(find.byType(BackButton));
    await tester.pumpAndSettle();
    expect(app.location, AppPaths.devices);
  });

  testWidgets('an unknown address offers the way home', (tester) async {
    final app = Harness();
    await app.signIn();
    await app.pumpApp(tester, at: '/nowhere');
    expect(find.text('找不到这个页面'), findsOneWidget);
    await tester.tap(find.text('回到首页'));
    await tester.pumpAndSettle();
    expect(app.location, AppPaths.devices);
  });

  testWidgets('another user does not see the previous list', (tester) async {
    final app = Harness();
    await app.signIn();
    await app.pumpApp(tester);
    expect(find.text('小满的熊'), findsOneWidget);
    await app.signIn(phone: '+8613900139000');
    await tester.pumpAndSettle();
    expect(find.text('小满的熊'), findsNothing);
    expect(find.text('还没有玩具'), findsOneWidget);
  });
}
