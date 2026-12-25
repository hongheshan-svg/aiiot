import 'package:aiiot_app/app/modules.dart';
import 'package:aiiot_app/core/api/api.dart';
import 'package:aiiot_app/core/config/app_config.dart';
import 'package:aiiot_app/core/fake/fake_backend.dart';
import 'package:aiiot_app/core/fake/fake_products.dart';
import 'package:aiiot_app/core/fake/fake_seed.dart';
import 'package:aiiot_app/core/modules/module_guard.dart';
import 'package:aiiot_app/core/modules/module_registry.dart';
import 'package:aiiot_app/core/modules/product_module.dart';
import 'package:aiiot_app/core/routing/app_paths.dart';
import 'package:aiiot_app/core/widgets/controls.dart';
import 'package:aiiot_app/features/devices/presentation/bind_device_page.dart';
import 'package:aiiot_app/features/devices/presentation/code_scanner.dart';
import 'package:aiiot_app/features/devices/presentation/trend_chart.dart';
import 'package:aiiot_app/features/devices/presentation/trends_page.dart';
import 'package:aiiot_app/modules/generic/generic_module.dart';
import 'package:aiiot_app/modules/toy/toy_card.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import '../../support/harness.dart';

/// A module whose own widgets all fail.
class _BrokenModule extends GenericModule {
  const _BrokenModule();

  @override
  Set<String> get names => const {'air_box'};

  @override
  Widget deviceBody(BuildContext context, DevicePageData page) =>
      throw StateError('broken');
}

void main() {
  late Harness app;

  Future<void> open(
    WidgetTester tester, {
    String? at,
    String phone = FakeBackend.plantPhone,
    Harness? harness,
  }) async {
    app = harness ?? Harness();
    await app.signIn(phone: phone);
    await app.pumpApp(tester, at: at);
  }

  Future<void> tap(WidgetTester tester, Finder finder) async {
    await tester.ensureVisible(finder);
    await tester.pumpAndSettle();
    await tester.tap(finder);
    await tester.pumpAndSettle();
  }

  Finder key(String name) => find.byKey(ValueKey(name));

  Future<void> scrollTo(WidgetTester tester, Finder finder) async {
    await tester.scrollUntilVisible(
      finder,
      250,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.pumpAndSettle();
  }

  group('module registry', () {
    test('an unknown module is drawn by the generic one', () {
      final registry = buildModules(const AppConfig(backend: Backend.fake));
      expect(registry.of('air_box'), same(registry.fallback));
      expect(registry.of(null), same(registry.fallback));
      expect(registry.of('photo_learning'), isNot(registry.fallback));
    });

    test('a module without a backend is not there with a real one', () {
      final registry = buildModules(const AppConfig(backend: Backend.http));
      expect(registry.of('photo_learning'), same(registry.fallback));
    });

    testWidgets('a failing module leaves the page standing', (tester) async {
      final errors = <Object>[];
      final previous = FlutterError.onError;
      FlutterError.onError = (details) => errors.add(details.exception);
      addTearDown(() => FlutterError.onError = previous);
      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: Column(
              children: [
                const Text('still here'),
                ModuleGuard(
                  builder: (_) => throw StateError('broken'),
                  fallback: (_) => const Text('fallback'),
                ),
              ],
            ),
          ),
        ),
      );
      FlutterError.onError = previous;
      expect(find.text('still here'), findsOneWidget);
      expect(find.text('fallback'), findsOneWidget);
      expect(errors, isNotEmpty);
    });

    testWidgets('and so does the device page of one', (tester) async {
      final errors = <Object>[];
      await open(
        tester,
        phone: FakeBackend.mixedPhone,
        harness: Harness(
          modules: ModuleRegistry(
            fallback: const GenericModule(),
            modules: const [_BrokenModule()],
          ),
        ),
      );
      final previous = FlutterError.onError;
      FlutterError.onError = (details) => errors.add(details.exception);
      addTearDown(() => FlutterError.onError = previous);
      await app.goTo(tester, AppPaths.device(FakeProducts.airBoxId));
      FlutterError.onError = previous;
      expect(errors, isNotEmpty);
      expect(find.text('办公室空气盒'), findsOneWidget);
      expect(find.text('在线'), findsWidgets);
    });
  });

  group('home', () {
    testWidgets('mixes products, the alarming one first', (tester) async {
      await open(tester, phone: FakeBackend.mixedPhone);
      expect(find.text('1 条告警进行中'), findsOneWidget);
      // Among other products a toy is a row like them.
      expect(find.byType(DeviceCard), findsNothing);
      expect(find.text('鱼塘网关'), findsOneWidget);
      final pond = tester.getTopLeft(find.text('鱼塘网关')).dy;
      expect(pond, lessThan(tester.getTopLeft(find.text('客厅小熊')).dy));
      // The meter behind the gateway is not listed.
      expect(find.text('增氧机电表'), findsNothing);
      await scrollTo(tester, find.text('办公室空气盒'));
      expect(find.text('二氧化碳'), findsOneWidget);
      expect(find.text('742 ppm'), findsOneWidget);
    });

    testWidgets('lists them all as rows of one width', (tester) async {
      await open(tester, phone: FakeBackend.mixedPhone);
      double width(String id) => tester.getSize(key('device.$id')).width;
      expect(width(FakeProducts.mixedToyId), width(FakeProducts.pondGatewayId));
    });

    testWidgets('toys alone keep their tiles', (tester) async {
      await open(tester, phone: FakeBackend.demoPhone);
      expect(
        tester.getSize(key('device.${FakeSeed.bearId}')).width,
        lessThan(200),
      );
    });

    testWidgets('a device without readings says when it was heard from', (
      tester,
    ) async {
      app = Harness();
      await app.signIn(phone: FakeBackend.mixedPhone);
      final pond = app.backend.accounts.values
          .expand((account) => account.devices)
          .firstWhere((d) => d.detail.id == FakeProducts.pondGatewayId);
      pond.detail = pond.detail.copyWith(properties: const []);
      await app.pumpApp(
        tester,
        at: AppPaths.device(FakeProducts.pondGatewayId),
      );
      expect(find.textContaining('数据更新于'), findsNothing);
      expect(find.textContaining('上次联系'), findsOneWidget);
    });

    testWidgets('names come in the language of the phone', (tester) async {
      await open(tester, harness: Harness(locale: const Locale('en', 'US')));
      expect(find.text('Workshop 1 gateway'), findsOneWidget);
      await app.goTo(tester, AppPaths.device(FakeProducts.pumpMeterId));
      await scrollTo(tester, find.text('Voltage'));
      expect(find.text('Voltage'), findsWidgets);
      expect(find.text('voltage'), findsNothing);
    });

    testWidgets('alarms are not offered to a toy owner', (tester) async {
      await open(tester, phone: FakeBackend.demoPhone);
      expect(key('devices.alarmList'), findsNothing);
      expect(key('devices.alarms'), findsNothing);
    });
  });

  group('industrial', () {
    testWidgets('a claim code adds a gateway and its meters', (tester) async {
      await open(tester, phone: '+8613900139000', at: AppPaths.bindDevice);
      expect(find.text('添加设备'), findsOneWidget);
      await tester.enterText(
        find.descendant(of: key('bind.code'), matching: find.byType(TextField)),
        '7q4k-m2x9-tdhr-3wbn-6e8f',
      );
      await tester.pumpAndSettle();
      await tap(tester, find.widgetWithText(FilledButton, '绑定'));
      expect(find.text('二号车间网关 添加好了'), findsOneWidget);
      await tap(tester, find.widgetWithText(FilledButton, '完成'));
      await scrollTo(tester, find.text('空压机电表'));
      expect(find.text('空压机电表'), findsOneWidget);
    });

    testWidgets('a toy owner can add another kind of device', (tester) async {
      await open(tester, phone: FakeBackend.demoPhone, at: AppPaths.bindDevice);
      expect(find.text('打开玩具'), findsOneWidget);
      await tap(tester, key('bind.otherDevice'));
      expect(find.text('添加设备'), findsOneWidget);
      expect(key('bind.scan'), findsOneWidget);
    });

    testWidgets('readings, an alarm and its acknowledgement', (tester) async {
      await open(tester, at: AppPaths.device(FakeProducts.pumpMeterId));
      expect(find.text('电压 251.3 V，高于上限 245 V'), findsOneWidget);
      await tap(tester, find.text('确认告警'));
      expect(find.textContaining('已由 App 用户确认'), findsOneWidget);
      expect(find.text('确认告警'), findsNothing);
      await scrollTo(tester, find.textContaining('数值可疑'));
    });

    testWidgets('past alarms are kept apart', (tester) async {
      await open(tester, at: AppPaths.alarms);
      expect(find.textContaining('电压 251.3 V'), findsOneWidget);
      expect(find.textContaining('温度 78.2'), findsNothing);
      await tap(tester, find.text('历史'));
      expect(find.textContaining('温度 78.2'), findsOneWidget);
      expect(find.textContaining('已解除'), findsOneWidget);
    });

    testWidgets('control asks first', (tester) async {
      await open(tester, at: AppPaths.device(FakeProducts.pumpMeterId));
      await scrollTo(tester, find.byType(AppSwitch));
      await tap(tester, find.byType(AppSwitch));
      expect(find.text('把“接触器”改为 关？'), findsOneWidget);
      await tap(tester, find.text('取消'));
      final pump = app.backend.accounts.values
          .expand((a) => a.devices)
          .firstWhere((d) => d.detail.id == FakeProducts.pumpMeterId);
      expect(pump.shadow.reported['relay'], true);
      await tap(tester, find.byType(AppSwitch));
      await tap(tester, find.widgetWithText(FilledButton, '确认'));
      expect(pump.shadow.reported['relay'], false);
    });

    testWidgets('a refused control says why', (tester) async {
      await open(tester, at: AppPaths.device(FakeProducts.lightMeterId));
      await scrollTo(tester, find.byType(AppSwitch));
      await tap(tester, find.byType(AppSwitch));
      await tap(tester, find.widgetWithText(FilledButton, '确认'));
      expect(find.textContaining('连接没有加密'), findsWidgets);
    });

    testWidgets('a trend over a chosen range', (tester) async {
      await open(
        tester,
        at: AppPaths.deviceTrends(FakeProducts.pumpMeterId, 'current'),
      );
      expect(find.byType(TrendChart), findsOneWidget);
      // The sample has hours without data.
      expect(find.textContaining('没有数据'), findsOneWidget);
      await tap(tester, find.text('7 天'));
      expect(find.byType(TrendChart), findsOneWidget);
    });
  });

  group('a history shorter than asked', () {
    final asked = DateTime.utc(2026);
    RangeNote note(Duration later, {bool truncated = false, bool? summary}) =>
        rangeNote((
          history: History(
            property: 'current',
            from: asked.add(later),
            to: asked.add(const Duration(days: 30)),
            widthSeconds: 0,
            points: const [],
            buckets: const [],
            truncated: truncated,
          ),
          askedFrom: asked,
        ), summary: summary ?? false);

    test('says which rule shortened it', () {
      const later = Duration(days: 1);
      expect(note(Duration.zero), RangeNote.none);
      expect(note(later), RangeNote.since);
      expect(note(Duration.zero, truncated: true), RangeNote.newest);
      // A later start of a cut summary is not a matter of access.
      expect(note(later, truncated: true, summary: true), RangeNote.summarised);
    });
  });

  group('a product without a module', () {
    testWidgets('is drawn from what the server sends', (tester) async {
      await open(
        tester,
        phone: FakeBackend.mixedPhone,
        at: AppPaths.device(FakeProducts.airBoxId),
      );
      await scrollTo(tester, key('service.calibrate'));
      expect(find.text('换气扇'), findsOneWidget);
      await tap(tester, key('service.calibrate'));
      await tester.enterText(find.byType(TextField).last, '3');
      await tester.pumpAndSettle();
      await tap(tester, find.widgetWithText(FilledButton, '执行'));
      // Marked as needing confirmation.
      expect(find.text('执行“校准传感器”？'), findsOneWidget);
    });
  });

  group('photo learning', () {
    testWidgets('shows sample data and says so', (tester) async {
      await open(
        tester,
        phone: FakeBackend.mixedPhone,
        at: AppPaths.device(FakeProducts.cameraId),
      );
      expect(find.textContaining('演示数据'), findsOneWidget);
      await tap(tester, key('detail.collection'));
      expect(find.text('台灯'), findsOneWidget);
      expect(find.textContaining('演示数据'), findsOneWidget);
    });
  });

  group('codes', () {
    test('six digits or a claim code', () {
      expect(isBindCode('123456'), isTrue);
      expect(isBindCode('7Q4K-M2X9-TDHR-3WBN-6E8F'), isTrue);
      expect(isBindCode('7Q4K M2X9 TDHR 3WBN 6E8F'), isTrue);
      expect(isBindCode('12345'), isFalse);
      expect(isBindCode('7Q4K-M2X9'), isFalse);
    });

    testWidgets('can be scanned or pasted', (tester) async {
      await open(
        tester,
        phone: '+8613900139000',
        at: AppPaths.bindDevice,
        harness: Harness(
          overrides: [
            codeScannerProvider.overrideWithValue((_) async => '975310'),
          ],
        ),
      );
      await tap(tester, key('bind.scan'));
      expect(find.text('975310'), findsOneWidget);
      tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
        SystemChannels.platform,
        (call) async =>
            call.method == 'Clipboard.getData' ? {'text': ' 112233 '} : null,
      );
      addTearDown(
        () => tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
          SystemChannels.platform,
          null,
        ),
      );
      await tap(tester, key('bind.paste'));
      expect(find.text('112233'), findsOneWidget);
    });
  });
}
