// The app on a phone against a real server and simulated toys, every flow
// through the real screens, in the order a parent would meet them. Run with
// tool/phone.sh; later flows build on what earlier ones did.

import 'package:aiiot_app/app/bootstrap.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:integration_test/integration_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'flows/account.dart';
import 'flows/characters.dart';
import 'flows/products.dart';
import 'flows/push.dart';
import 'flows/toys.dart';
import 'flows/wake.dart';
import 'support/helper.dart';
import 'support/robot.dart';

void main() {
  final binding = IntegrationTestWidgetsFlutterBinding.ensureInitialized();
  binding.framePolicy = LiveTestWidgetsFlutterBindingFramePolicy.fullyLive;
  // A tap that misses is a defect: something covers the target.
  WidgetController.hitTestWarningShouldBeFatal = true;

  testWidgets('the app, flow by flow', (tester) async {
    final helper = Helper();
    final int phase;
    try {
      phase = await helper.phase();
    } on Exception catch (error) {
      // Opened by hand after a run: just the app, its data untouched.
      debugPrint('No helper, no suite: $error');
      await bootstrap();
      return;
    }
    final robot = Robot(tester, helper);
    final report = FlutterError.onError;
    // The app replaces it for its modules; the framework wants it back.
    final errorWidget = ErrorWidget.builder;
    FlutterError.onError = (details) {
      debugPrint('$details');
      robot.errors.add(
        '${details.exceptionAsString()} ${details.context ?? ''}',
      );
    };
    try {
      if (phase == 1) {
        await const FlutterSecureStorage().deleteAll();
        await SharedPreferencesAsync().clear();
      }
      tester.platformDispatcher.platformBrightnessTestValue = Brightness.light;
      await bootstrap();
      await robot.settle();
      if (phase == 1) {
        await signingIn(robot);
        await helper.restart();
        // The app is stopped from outside while this waits.
        await Future<void>.delayed(const Duration(minutes: 1));
        fail('the app was not restarted');
      }
      final toys = Toys();
      await sessionRestored(robot);
      await addingToys(robot, toys);
      await usingToys(robot, toys);
      await characters(robot, toys);
      await conversations(robot, toys);
      await notOffered(robot, toys);
      await settings(robot);
      await unbinding(robot, toys);
      await wakeWords(robot, toys);
      final plant = Plant();
      await claiming(robot, plant);
      await industrial(robot, plant);
      await pushes(robot, plant);
      await deletingAccount(robot);
      await helper.done();
    } finally {
      tester.platformDispatcher.clearPlatformBrightnessTestValue();
      FlutterError.onError = report;
      ErrorWidget.builder = errorWidget;
    }
  }, timeout: const Timeout(Duration(minutes: 25)));
}
