import 'package:aiiot_app/core/fake/fake_seed.dart';
import 'package:aiiot_app/core/routing/app_paths.dart';
import 'package:aiiot_app/core/widgets/app_scaffold.dart';
import 'package:aiiot_app/modules/toy/toy_paths.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import '../support/harness.dart';

void main() {
  final bear = AppPaths.device(FakeSeed.bearId);

  // How each page is reached by tapping is tested by the feature owning it.
  final session = ToyPaths.sessionMessages(
    FakeSeed.bearId,
    '0193f9a0-2000-7000-8000-000000000001',
  );
  for (final path in [
    AppPaths.devices,
    AppPaths.bindDevice,
    bear,
    AppPaths.deviceServices(FakeSeed.bearId),
    AppPaths.deviceFirmware(FakeSeed.bearId),
    ToyPaths.sessions(FakeSeed.bearId),
    session,
    ToyPaths.agents,
    ToyPaths.createAgent,
    ToyPaths.pickVoice,
    ToyPaths.agent(FakeSeed.explorerId),
    ToyPaths.editAgent(FakeSeed.explorerId),
    AppPaths.profile,
    AppPaths.editProfile,
    AppPaths.settings,
    AppPaths.deleteAccount,
    AppPaths.legal,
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

  testWidgets('the Wi-Fi setup address opens the guide', (tester) async {
    final app = Harness();
    await app.signIn();
    await app.pumpApp(tester, at: ToyPaths.provisioning);
    expect(app.location, '${AppPaths.bindDevice}?step=guide');
    expect(find.text('用玩具热点连 WiFi'), findsOneWidget);
  });

  testWidgets('there are two tabs', (tester) async {
    final app = Harness();
    await app.signIn();
    await app.pumpApp(tester);
    expect(find.text('首页'), findsOneWidget);
    expect(find.text('我的'), findsOneWidget);
    expect(find.text('角色'), findsNothing);
    await tester.tap(find.text('我的'));
    await tester.pumpAndSettle();
    expect(app.location, AppPaths.profile);
  });

  testWidgets('a section outside the tabs covers the bar', (tester) async {
    final app = Harness();
    await app.signIn();
    await app.pumpApp(tester, at: ToyPaths.agents);
    expect(find.text('我的'), findsNothing);
    await tester.tap(find.byType(BackCircleButton));
    await tester.pumpAndSettle();
    expect(app.location, AppPaths.devices);
  });

  testWidgets('back from a deep link climbs to the tab', (tester) async {
    final app = Harness();
    await app.signIn();
    await app.pumpApp(tester, at: ToyPaths.sessions(FakeSeed.bearId));
    await tester.tap(find.byType(BackCircleButton));
    await tester.pumpAndSettle();
    expect(app.location, bear);
    await tester.tap(find.byType(BackCircleButton));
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
    expect(find.text('还没有设备'), findsOneWidget);
  });
}
