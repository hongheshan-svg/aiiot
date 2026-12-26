import 'dart:async';

import 'package:aiiot_app/core/api/api.dart';
import 'package:aiiot_app/core/brand/brand_config.dart';
import 'package:aiiot_app/core/fake/fake_backend.dart';
import 'package:aiiot_app/core/fake/fake_seed.dart';
import 'package:aiiot_app/core/routing/app_paths.dart';
import 'package:aiiot_app/core/widgets/app_scaffold.dart';
import 'package:aiiot_app/core/widgets/buttons.dart';
import 'package:aiiot_app/core/widgets/cards.dart';
import 'package:aiiot_app/core/widgets/controls.dart';
import 'package:aiiot_app/features/devices/devices_paths.dart';
import 'package:aiiot_app/features/devices/presentation/device_firmware_page.dart';
import 'package:aiiot_app/modules/toy/toy_paths.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import '../../support/harness.dart';

void main() {
  const bear = FakeSeed.bearId;
  const rocket = FakeSeed.rocketId;
  late Harness app;

  FakeDevice toy(String id) => app.backend.accounts.values.first.device(id);

  Future<void> open(
    WidgetTester tester,
    String at, {
    Locale locale = const Locale('zh', 'CN'),
    BrandConfig brand = testBrand,
    void Function()? before,
  }) async {
    app = Harness(locale: locale, brand: brand);
    await app.signIn();
    before?.call();
    await app.pumpApp(tester, at: at);
  }

  Future<void> tap(WidgetTester tester, Finder finder) async {
    await tester.ensureVisible(finder);
    // The list moves first; the tap goes where the control then is.
    await tester.pumpAndSettle();
    await tester.tap(finder);
    await tester.pumpAndSettle();
  }

  Future<void> pull(WidgetTester tester) async {
    await tester.fling(find.byType(ListView).first, const Offset(0, 400), 1000);
    await tester.pumpAndSettle();
  }

  /// Lets a floating message run out, so no timer is left.
  Future<void> expireMessages(WidgetTester tester) =>
      tester.pump(const Duration(seconds: 5));

  Finder row(String title) => find.widgetWithText(ListRow, title);
  Finder button(String label) => find.widgetWithText(FilledButton, label);
  AppSlider slider(WidgetTester tester, String title) => tester.widget(
    find.descendant(of: row(title), matching: find.byType(AppSlider)),
  );

  void offer({FirmwareUpgradeStatus? status, bool force = false}) =>
      toy(bear).firmware = DeviceFirmware(
        currentVersion: '2.6.1',
        available: FirmwareRelease(
          version: '2.7.0',
          size: 2621440,
          force: force,
        ),
        upgradeStatus: status,
      );

  void asMember() =>
      toy(bear).detail = toy(bear).detail
          .copyWith(bindingRole: BindingRole.member);
  void disable() =>
      toy(bear).detail = toy(bear).detail
          .copyWith(status: DeviceStatus.disabled);

  group('detail', () {
    testWidgets('shows the toy, its character and firmware', (tester) async {
      await open(tester, AppPaths.device(bear));
      expect(find.text('小满的熊'), findsOneWidget);
      expect(find.text('在线 · 电量 76%'), findsOneWidget);
      expect(find.text('在线'), findsOneWidget);
      expect(find.textContaining('故事熊'), findsOneWidget);
      expect(find.text('有新版本'), findsOneWidget);
      expect(slider(tester, '音量').value, 50);
    });

    testWidgets('an offline toy says when it was last heard', (tester) async {
      await open(tester, AppPaths.device(rocket));
      expect(find.text('离线'), findsOneWidget);
      expect(find.textContaining('上次联系 5 小时前'), findsOneWidget);
    });

    testWidgets('a value for an offline toy waits', (tester) async {
      await open(tester, AppPaths.device(rocket));
      slider(tester, '音量').onChangeEnd!(70);
      await tester.pumpAndSettle();
      expect(slider(tester, '音量').value, 70);
      expect(find.text('下次说话时生效'), findsOneWidget);
      expect(toy(rocket).shadow.desired, {'volume': 70});
    });

    testWidgets('switch and choice are sent', (tester) async {
      await open(tester, AppPaths.device(bear));
      await tester.scrollUntilVisible(
        find.byType(AppSwitch),
        200,
        scrollable: find.byType(Scrollable).first,
      );
      await tap(tester, find.byType(AppSwitch));
      expect(toy(bear).shadow.reported['night_light'], true);
      await tap(tester, row('屏幕主题'));
      await tap(tester, find.text('深色'));
      expect(toy(bear).shadow.reported['theme'], 'dark');
    });

    testWidgets('a change in progress blocks the control', (tester) async {
      await open(tester, AppPaths.device(bear));
      final gate = Completer<void>();
      app.server.hold = gate.future;
      slider(tester, '音量').onChangeEnd!(20);
      await tester.pump();
      expect(slider(tester, '音量').value, 20);
      expect(slider(tester, '音量').onChangeEnd, isNull);
      gate.complete();
      app.server.hold = null;
      await tester.pumpAndSettle();
      expect(slider(tester, '音量').onChangeEnd, isNotNull);
    });

    testWidgets('a value the toy does not take is said so', (tester) async {
      await open(
        tester,
        AppPaths.device(bear),
        before: () => toy(bear).refusesControl = true,
      );
      slider(tester, '音量').onChangeEnd!(20);
      await tester.pumpAndSettle();
      expect(slider(tester, '音量').value, 50);
      // On the row and as a message.
      expect(find.text('玩具没有执行这次改动'), findsNWidgets(2));
      await expireMessages(tester);
      expect(find.text('玩具没有执行这次改动'), findsOneWidget);

      toy(bear).refusesControl = false;
      slider(tester, '音量').onChangeEnd!(30);
      await tester.pumpAndSettle();
      expect(find.text('玩具没有执行这次改动'), findsNothing);
    });

    for (final (code, message) in [
      ('link_not_encrypted', '连接没有加密，改动没有发送'),
      ('something_new', '玩具没有执行这次改动'),
    ]) {
      testWidgets('says why a change failed: $code', (tester) async {
        await open(
          tester,
          AppPaths.device(bear),
          before: () => toy(bear)
            ..refusesControl = true
            ..refusalCode = code,
        );
        slider(tester, '音量').onChangeEnd!(20);
        await tester.pumpAndSettle();
        // On the row and as a message.
        expect(find.text(message), findsNWidgets(2));
        await expireMessages(tester);
        expect(find.text(message), findsOneWidget);
      });
    }

    testWidgets('a value still on its way is looked for again', (tester) async {
      await open(tester, AppPaths.device(bear));
      final shadow = toy(bear).shadow;
      toy(bear).shadow = shadow.copyWith(
        desired: {'volume': 20},
        version: shadow.version + 1,
      );
      await pull(tester);
      expect(find.text('等玩具确认'), findsOneWidget);
      // It fails: withdrawn, with nothing new reported.
      toy(bear).shadow = shadow.copyWith(version: shadow.version + 2);
      await tester.pump(const Duration(seconds: 3));
      await tester.pumpAndSettle();
      expect(find.text('等玩具确认'), findsNothing);
      expect(slider(tester, '音量').value, 50);
      expect(find.text('玩具没有执行这次改动'), findsNWidgets(2));
      await expireMessages(tester);
    });

    testWidgets('an uncertain save says so and keeps the page', (tester) async {
      await open(tester, AppPaths.device(bear));
      app.server.outage = const ApiException(ApiException.timeout);
      slider(tester, '音量').onChangeEnd!(20);
      await tester.pumpAndSettle();
      expect(find.text('未收到保存结果，请刷新资料确认，勿重复提交'), findsOneWidget);
      expect(slider(tester, '音量').value, 50);
      expect(find.textContaining('刷新失败'), findsOneWidget);
      await expireMessages(tester);
    });

    testWidgets('a disabled toy cannot be adjusted', (tester) async {
      await open(tester, AppPaths.device(bear), before: disable);
      expect(find.text('已禁用'), findsOneWidget);
      expect(find.textContaining('已被停用'), findsOneWidget);
      expect(slider(tester, '音量').onChangeEnd, isNull);
    });

    testWidgets('a member cannot change the character', (tester) async {
      await open(tester, AppPaths.device(bear), before: asMember);
      expect(find.textContaining('只有绑定玩具的家长'), findsOneWidget);
      expect(tester.widget<ListRow>(row('角色与声音')).onTap, isNull);
    });

    testWidgets('the character opens and back returns', (tester) async {
      await open(tester, AppPaths.device(bear));
      await tap(tester, row('角色与声音'));
      // The characters page is told which toy it is choosing for.
      final page = find.byType(BackCircleButton);
      expect(page, findsOneWidget);
      expect(find.text('在线 · 电量 76%'), findsNothing);
      await tap(tester, find.byType(BackCircleButton));
      expect(app.location, AppPaths.device(bear));
    });

    testWidgets('pulling reloads and a failure keeps the page', (tester) async {
      await open(tester, AppPaths.device(bear));
      app.server.outage = const ApiException(ApiException.network);
      await pull(tester);
      expect(find.textContaining('刷新失败'), findsOneWidget);
      app.server.outage = null;
      await tap(tester, find.textContaining('刷新失败'));
      expect(find.textContaining('刷新失败'), findsNothing);
      await expireMessages(tester);
    });

    testWidgets('a failed load can be retried', (tester) async {
      await open(
        tester,
        AppPaths.device(bear),
        before: () =>
            app.server.outage = const ApiException(ApiException.network),
      );
      expect(find.text('读取失败，请重试'), findsOneWidget);
      app.server.outage = null;
      await tap(tester, button('重试'));
      expect(find.text('小满的熊'), findsOneWidget);
    });

    testWidgets('an unknown toy is said to be missing', (tester) async {
      await open(tester, AppPaths.device('nope'));
      expect(find.text('设备不存在或无权访问'), findsOneWidget);
    });
  });

  group('information', () {
    testWidgets('opens from the menu and renames', (tester) async {
      await open(tester, AppPaths.device(bear));
      await tap(
        tester,
        find.byWidgetPredicate(
          (widget) => widget is RoundIconButton && widget.label == '更多',
        ),
      );
      await tap(tester, find.text('设备信息'));
      expect(app.location, DevicesPaths.info(bear));
      expect(find.text('TB-2026-000101'), findsOneWidget);
      expect(tester.widget<FilledButton>(button('保存')).onPressed, isNull);

      await tester.enterText(find.byType(TextField), ' 胖胖熊 ');
      await tester.pumpAndSettle();
      await tap(tester, button('保存'));
      expect(toy(bear).detail.name, '胖胖熊');
      expect(find.text('保存成功'), findsOneWidget);
      await expireMessages(tester);
      await tap(tester, find.byType(BackCircleButton));
      expect(find.text('胖胖熊'), findsOneWidget);
    });

    testWidgets('long press copies the serial number', (tester) async {
      final copied = <Object?>[];
      tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
        SystemChannels.platform,
        (call) async {
          if (call.method == 'Clipboard.setData') copied.add(call.arguments);
          return null;
        },
      );
      await open(tester, DevicesPaths.info(bear));
      await tester.longPress(find.text('TB-2026-000101'));
      await tester.pumpAndSettle();
      expect(copied, [
        {'text': 'TB-2026-000101'},
      ]);
      await expireMessages(tester);
    });

    testWidgets('unbinding asks first, then goes home', (tester) async {
      await open(tester, DevicesPaths.info(bear));
      await tap(tester, find.text('解绑玩具'));
      expect(find.textContaining('确定解绑“小满的熊”'), findsOneWidget);
      await tap(tester, find.text('取消'));
      expect(app.location, DevicesPaths.info(bear));

      await tap(tester, find.text('解绑玩具'));
      await tap(tester, button('解绑'));
      expect(app.location, AppPaths.devices);
      expect(find.text('已解绑'), findsOneWidget);
      expect(find.text('小满的熊'), findsNothing);
      await expireMessages(tester);
    });

    testWidgets('an uncertain unbind stays on the page', (tester) async {
      await open(tester, DevicesPaths.info(bear));
      app.server.outage = const ApiException(ApiException.timeout);
      await tap(tester, find.text('解绑玩具'));
      await tap(tester, button('解绑'));
      expect(app.location, DevicesPaths.info(bear));
      expect(find.text('未收到保存结果，请刷新资料确认，勿重复提交'), findsOneWidget);
      await expireMessages(tester);
    });

    testWidgets('a member sees the name and may only leave', (tester) async {
      await open(tester, DevicesPaths.info(bear), before: asMember);
      expect(find.byType(TextField), findsNothing);
      expect(button('保存'), findsNothing);
      await tap(tester, find.text('解绑玩具'));
      expect(find.textContaining('主人和其他成员不受影响'), findsOneWidget);
    });
  });

  group('functions', () {
    const status = '查看设备状态';

    testWidgets('a function with arguments asks for them', (tester) async {
      await open(tester, AppPaths.deviceServices(bear));
      await tap(tester, row('设置音量'));
      await tap(tester, button('执行'));
      expect(find.text('请填写这一项'), findsOneWidget);
      await tester.enterText(find.byType(TextField), '200');
      await tap(tester, button('执行'));
      expect(find.text('请检查填写的内容'), findsOneWidget);
      await tester.enterText(find.byType(TextField), '30');
      await tap(tester, button('执行'));
      expect(find.text('已完成'), findsOneWidget);
      expect(toy(bear).shadow.reported['volume'], 30);
      await expireMessages(tester);
    });

    testWidgets('a choice is named like the property', (tester) async {
      await open(tester, AppPaths.deviceServices(bear));
      await tap(tester, row('切换屏幕主题'));
      await tap(tester, find.text('深色'));
      await tap(tester, button('执行'));
      expect(toy(bear).shadow.reported['theme'], 'dark');
      await expireMessages(tester);
    });

    testWidgets('an answer with content is shown', (tester) async {
      await open(tester, AppPaths.deviceServices(bear));
      await tap(tester, row(status));
      await tap(tester, button('执行'));
      expect(find.text('50%'), findsOneWidget);
    });

    testWidgets('shows progress, then an uncertain result', (tester) async {
      await open(tester, AppPaths.deviceServices(bear));
      final gate = Completer<void>();
      app.server.hold = gate.future;
      app.server.outage = ApiException.known(ErrorCode.deviceTimeout, 504);
      await tap(tester, row(status));
      await tester.tap(button('执行'));
      await tester.pump(const Duration(seconds: 1));
      expect(find.textContaining('正在执行“$status”'), findsOneWidget);
      expect(tester.widget<ListRow>(row('设置音量')).onTap, isNull);
      gate.complete();
      app.server.hold = null;
      await tester.pumpAndSettle();
      expect(find.textContaining('可能已经生效'), findsOneWidget);
      await expireMessages(tester);
    });

    testWidgets('nothing runs on an offline toy', (tester) async {
      await open(tester, AppPaths.deviceServices(rocket));
      expect(find.textContaining('玩具现在不在线'), findsOneWidget);
      expect(tester.widget<ListRow>(row('设置音量')).onTap, isNull);
    });

    testWidgets('an unsupported function and an empty list', (tester) async {
      await open(
        tester,
        AppPaths.deviceServices(bear),
        before: () => toy(bear).services = const [
          ThingService(
            id: 'x',
            name: '复杂功能',
            named: true,
            widget: 'form',
            confirm: false,
            inputSchema: {
              'properties': {
                'list': {'type': 'array'},
              },
              'required': ['list'],
            },
          ),
        ],
      );
      expect(find.text('App 暂时不能使用这个功能'), findsOneWidget);
      toy(bear).services = const [];
      await pull(tester);
      expect(find.textContaining('没有可以在这里使用的功能'), findsOneWidget);
    });
  });

  group('firmware', () {
    testWidgets('shows both versions and the upgrade button', (tester) async {
      await open(tester, AppPaths.deviceFirmware(bear));
      expect(find.text('2.6.1'), findsOneWidget);
      expect(find.text('2.7.0'), findsOneWidget);
      expect(find.text('2.5 MB'), findsOneWidget);
      expect(find.textContaining('点“升级”后'), findsOneWidget);
      expect(find.text('唤醒更灵敏，修复若干问题。'), findsOneWidget);
      expect(button('升级'), findsOneWidget);
    });

    for (final (status, force, message) in [
      (null, true, '重要更新'),
      (FirmwareUpgradeStatus.succeeded, false, '升级完成'),
      (FirmwareUpgradeStatus.failed, false, '升级没有成功'),
    ]) {
      testWidgets('says $message', (tester) async {
        await open(
          tester,
          AppPaths.deviceFirmware(bear),
          before: () => offer(status: status, force: force),
        );
        expect(find.textContaining(message), findsOneWidget);
      });
    }

    testWidgets('firmware unavailable: shows what the toy reported', (
      tester,
    ) async {
      await open(
        tester,
        AppPaths.deviceFirmware(bear),
        before: () => toy(bear).firmwareUnavailable = true,
      );
      expect(find.text('当前版本'), findsOneWidget);
      expect(find.text('2.6.1'), findsOneWidget);
      expect(find.textContaining('重试'), findsNothing);
    });

    testWidgets('latest and unknown versions', (tester) async {
      await open(tester, AppPaths.deviceFirmware(rocket));
      expect(find.text('已是最新版本'), findsOneWidget);
      toy(rocket).firmware = const DeviceFirmware();
      await pull(tester);
      expect(find.text('这台玩具暂时没有版本信息'), findsOneWidget);
    });

    testWidgets('an update under way is checked until it ends', (tester) async {
      await open(
        tester,
        AppPaths.deviceFirmware(bear),
        before: () => offer(status: FirmwareUpgradeStatus.pending),
      );
      expect(find.textContaining('已安排升级'), findsOneWidget);
      offer(status: FirmwareUpgradeStatus.downloading);
      await tester.pump(DeviceFirmwarePage.pollInterval);
      await tester.pumpAndSettle();
      expect(find.text('正在升级，请不要关机'), findsOneWidget);

      app.server.outage = const ApiException(ApiException.network);
      await tester.pump(DeviceFirmwarePage.pollInterval);
      await tester.pumpAndSettle();
      expect(find.textContaining('刷新失败'), findsOneWidget);
      expect(find.text('正在升级，请不要关机'), findsOneWidget);
      app.server.outage = null;

      // Not while the app is in the background.
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
      toy(bear).firmware = const DeviceFirmware(currentVersion: '2.7.0');
      await tester.pump(DeviceFirmwarePage.pollInterval * 2);
      expect(find.text('正在升级，请不要关机'), findsOneWidget);
      tester.binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed);
      await tester.pump(DeviceFirmwarePage.pollInterval);
      await tester.pumpAndSettle();
      expect(find.text('已是最新版本'), findsOneWidget);
    });

    testWidgets('a failed load can be retried', (tester) async {
      await open(
        tester,
        AppPaths.deviceFirmware(bear),
        before: () =>
            app.server.outage = const ApiException(ApiException.network),
      );
      app.server.outage = null;
      await tap(tester, button('重试'));
      expect(find.text('2.7.0'), findsOneWidget);
    });
  });

  group('upgrade', () {
    testWidgets('confirms, schedules and follows it to the end', (
      tester,
    ) async {
      await open(tester, AppPaths.deviceFirmware(bear));
      await tap(tester, button('升级'));
      expect(find.text('升级玩具'), findsOneWidget);
      expect(find.text('安装时请不要关机。'), findsOneWidget);
      await tap(tester, find.widgetWithText(TextButton, '取消'));
      expect(toy(bear).firmware.upgradeStatus, isNull);

      await tap(tester, button('升级'));
      await tap(
        tester,
        find.descendant(of: find.byType(Dialog), matching: button('升级')),
      );
      expect(find.textContaining('已安排升级'), findsOneWidget);
      expect(find.byType(FilledButton), findsNothing);

      app.now = app.now.add(const Duration(seconds: 7));
      await tester.pump(DeviceFirmwarePage.pollInterval);
      await tester.pumpAndSettle();
      expect(find.textContaining('正在升级'), findsOneWidget);
      app.now = app.now.add(const Duration(seconds: 15));
      await tester.pump(DeviceFirmwarePage.pollInterval);
      await tester.pumpAndSettle();
      expect(find.text('已是最新版本'), findsOneWidget);
      expect(find.text('2.7.0'), findsOneWidget);
    });

    testWidgets('a failed one can be retried', (tester) async {
      await open(
        tester,
        AppPaths.deviceFirmware(bear),
        before: () => offer(status: FirmwareUpgradeStatus.failed, force: false),
      );
      await tap(tester, button('重试'));
      await tap(
        tester,
        find.descendant(of: find.byType(Dialog), matching: button('升级')),
      );
      expect(find.textContaining('已安排升级'), findsOneWidget);
      await app.goTo(tester, AppPaths.devices);
    });

    testWidgets('an offline toy installs later', (tester) async {
      await open(
        tester,
        AppPaths.deviceFirmware(bear),
        before: () =>
            toy(bear).detail = toy(bear).detail.copyWith(online: false),
      );
      expect(find.text('玩具现在不在线，联网并启动后才会安装'), findsOneWidget);
    });

    testWidgets('only the owner has the button', (tester) async {
      await open(tester, AppPaths.deviceFirmware(bear), before: asMember);
      expect(find.byType(FilledButton), findsNothing);
      expect(find.textContaining('只有玩具的主人'), findsOneWidget);
    });

    for (final (code, message) in [
      (ErrorCode.firmwareNothingToUpgrade, '现在没有可以升级的版本'),
      (ErrorCode.firmwareUpgradeInProgress, '正在升级中，请稍等'),
      (ErrorCode.deviceDisabled, '这台设备已被停用，请联系客服'),
    ]) {
      testWidgets('a refusal says why: ${code.toJson()}', (tester) async {
        await open(tester, AppPaths.deviceFirmware(bear));
        await tap(tester, button('升级'));
        app.server.outage = ApiException.known(code, 409);
        await tap(
          tester,
          find.descendant(of: find.byType(Dialog), matching: button('升级')),
        );
        expect(find.text(message), findsOneWidget);
        await expireMessages(tester);
      });
    }
  });

  group('voice lock', () {
    Future<void> openLock(WidgetTester tester, {void Function()? before}) =>
        open(
          tester,
          ToyPaths.voiceLock(bear),
          brand: voiceBrand(),
          before: before,
        );

    void forget() {
      final account = app.backend.accounts.values.first;
      account.members.clear();
    }

    testWidgets('has its row on the toy only with the feature', (tester) async {
      await open(tester, AppPaths.device(bear));
      expect(find.text('只回应登记过的人'), findsNothing);
      await open(tester, AppPaths.device(bear), brand: voiceBrand());
      await tap(tester, row('只回应登记过的人'));
      expect(app.location, ToyPaths.voiceLock(bear));
      expect(find.text('已录入 1 人'), findsOneWidget);
      expect(find.text('严格模式可能不理孩子'), findsOneWidget);
      await tap(tester, row('宽松'));
      expect(find.text('保存成功'), findsOneWidget);
      await expireMessages(tester);
      await tap(tester, find.byType(BackCircleButton));
      expect(
        find.descendant(of: row('只回应登记过的人'), matching: find.text('宽松')),
        findsOneWidget,
      );
    });

    testWidgets('strict is confirmed first', (tester) async {
      await openLock(tester);
      await tap(tester, row('严格'));
      expect(find.text('使用严格模式？'), findsOneWidget);
      await tap(tester, find.widgetWithText(TextButton, '取消'));
      expect(toy(bear).detail.voiceLock, VoiceLock.off);
      await tap(tester, row('严格'));
      await tap(tester, button('使用严格模式'));
      expect(toy(bear).detail.voiceLock, VoiceLock.strict);
      await expireMessages(tester);
    });

    testWidgets('needs an enrolled voice, but can always be turned off', (
      tester,
    ) async {
      await openLock(
        tester,
        before: () {
          forget();
          toy(bear).detail = toy(bear).detail
              .copyWith(voiceLock: VoiceLock.soft);
        },
      );
      expect(find.text('先录入至少一位家庭成员的声音，才能打开。'), findsOneWidget);
      expect(tester.widget<ListRow>(row('严格')).onTap, isNull);
      await tap(tester, row('关闭'));
      expect(toy(bear).detail.voiceLock, VoiceLock.off);
      await expireMessages(tester);
    });

    testWidgets('a voiceprint gone meanwhile is reported', (tester) async {
      await openLock(tester);
      forget();
      await tap(tester, row('宽松'));
      expect(find.text('请先录入至少一位家庭成员的声音'), findsOneWidget);
      expect(find.text('已录入 0 人'), findsOneWidget);
      await expireMessages(tester);
    });

    testWidgets('others only see it', (tester) async {
      await openLock(tester, before: asMember);
      expect(tester.widget<ListRow>(row('宽松')).onTap, isNull);
      expect(tester.widget<ListRow>(row('关闭')).onTap, isNull);
    });

    testWidgets('switched off, the page says so', (tester) async {
      await open(tester, ToyPaths.voiceLock(bear));
      expect(find.text('这项功能目前没有开放'), findsOneWidget);
    });

    testWidgets('links to the members and back', (tester) async {
      await openLock(tester);
      await tap(tester, row('家庭成员'));
      expect(app.location, ToyPaths.members);
      await tap(tester, find.byType(BackCircleButton));
      expect(app.location, ToyPaths.voiceLock(bear));
    });

    testWidgets('a failed load can be retried', (tester) async {
      await openLock(
        tester,
        before: () =>
            app.server.outage = const ApiException(ApiException.network),
      );
      app.server.outage = null;
      await tap(tester, button('重试'));
      expect(find.text('宽松'), findsOneWidget);
    });
  });

  testWidgets('the English pages fit a 390 point screen', (tester) async {
    await open(tester, AppPaths.devices, locale: const Locale('en'));
    for (final path in [
      AppPaths.device(bear),
      AppPaths.device(rocket),
      DevicesPaths.info(bear),
      AppPaths.deviceServices(rocket),
      AppPaths.deviceFirmware(bear),
    ]) {
      await app.goTo(tester, path);
      tester.view.physicalSize = const Size(320 * 3, 640 * 3);
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull, reason: path);
    }
  });
}
