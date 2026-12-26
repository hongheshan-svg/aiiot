// The other products: gateways claimed with a code, their meters, alarms and
// controls, and a product that no module of the app knows.

import 'package:aiiot_app/app/router.dart';
import 'package:aiiot_app/core/api/api.dart';
import 'package:aiiot_app/core/modules/device_strings.dart';
import 'package:aiiot_app/core/routing/app_paths.dart';
import 'package:aiiot_app/core/widgets/controls.dart';
import 'package:aiiot_app/features/alarms/alarms_strings.dart';
import 'package:aiiot_app/features/alarms/data/alarms_repository_provider.dart';
import 'package:aiiot_app/features/devices/data/devices_repository_provider.dart';
import 'package:aiiot_app/features/devices/devices_strings.dart';
import 'package:aiiot_app/features/devices/presentation/trend_chart.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import '../support/robot.dart';
import 'push.dart';

const _gatewayCode = String.fromEnvironment('PHONE_GATEWAY_CODE');
const _openGatewayCode = String.fromEnvironment('PHONE_OPEN_GATEWAY_CODE');
const _boxCode = String.fromEnvironment('PHONE_BOX_CODE');

/// The gateways and their meters, once claimed.
class Plant {
  String gateway = '';
  String pump = '';
  String openGateway = '';
  String aerator = '';
  String box = '';
}

DeviceStrings _words(BuildContext context) => DeviceStrings.generic(
  Localizations.localeOf(context),
  const DeviceWords(thing: '', unbind: ''),
);

Future<List<Device>> _home(Robot r) async =>
    (await r.app.read(devicesRepositoryProvider).list()).items;

Future<void> _open(Robot r, String id) async {
  r.app.read(routerProvider).go(AppPaths.devices);
  await r.settle();
  await r.tapKey('device.$id');
  await r.at(AppPaths.device(id));
}

/// Adds what [code] stands for from the page for any code.
Future<String> _claim(Robot r, String code, {String? shot}) async {
  final before = {for (final d in await _home(r)) d.id};
  await r.type('bind.code', code);
  await r.closeKeyboard();
  if (shot != null) await r.shot(shot);
  await r.tapKey('bind.submit');
  await r.see(byKey('bind.done'));
  final added = (await _home(r)).firstWhere((d) => !before.contains(d.id));
  await r.tapKey('bind.done');
  await r.at(AppPaths.device(added.id));
  return added.id;
}

Future<String> _child(Robot r, String gateway) async =>
    (await r.app.read(devicesRepositoryProvider).children(gateway))
        .items
        .single
        .id;

Future<void> claiming(Robot r, Plant plant) async {
  await r.flow('claim a gateway with its code, beside the toys', () async {
    r.app.read(routerProvider).go(AppPaths.devices);
    await r.settle();
    await r.tapKey('devices.add');
    // Who has toys only starts with the toy's guide.
    await r.tapKey('bind.otherDevice');
    await r.see(byKey('bind.scan'));
    await r.shot('bind-any-code');
    plant.gateway = await _claim(r, _gatewayCode, shot: 'bind-claim-code');
    plant.pump = await _child(r, plant.gateway);
    await r.see(byKey('device.${plant.pump}'));
    await r.shot('gateway');
    await r.back();
    await r.at(AppPaths.devices);
    // The first device that can raise alarms.
    await allowingPushes(r);

    // With more than one kind of device, the neutral page comes first.
    await r.tapKey('devices.add');
    await r.see(byKey('bind.scan'));
    plant.openGateway = await _claim(r, _openGatewayCode);
    plant.aerator = await _child(r, plant.openGateway);
    await r.back();
    await r.at(AppPaths.devices);
    await r.tapKey('devices.add');
    plant.box = await _claim(r, _boxCode);
    await r.back();
    await r.at(AppPaths.devices);
  });
}

Future<void> industrial(Robot r, Plant plant) async {
  await r.flow('a meter: readings, its alarm, acknowledged', () async {
    final alarms = r.app.read(alarmsRepositoryProvider);
    final alarm = await r.until(
      'the alarm on the server',
      () async => (await alarms.list(active: true)).items.firstOrNull,
    );
    expect(alarm.deviceId, plant.pump);
    r.app.read(routerProvider).go(AppPaths.devices);
    await r.settle();
    await r.see(byKey('devices.alarms'));
    await r.shot('home-mixed');
    await _open(r, plant.gateway);
    await r.tapKey('device.${plant.pump}');
    await r.at(AppPaths.device(plant.pump));
    await r.see(byKey('alarm.${alarm.id}'));
    await r.shot('meter-alarm');
    await r.reveal(byKey('property.voltage'));
    await r.shot('meter-readings');
    await r.tester.drag(
      find.byType(ListView).hitTestable().first,
      const Offset(0, 900),
    );
    await r.settle();
    await r.tapKey('alarm.ack.${alarm.id}');
    await r.gone(byKey('alarm.ack.${alarm.id}'));
    await r.shot('meter-acknowledged');
  });

  await r.flow('a meter: its trend and the list of alarms', () async {
    await _open(r, plant.gateway);
    await r.tapKey('device.${plant.pump}');
    await r.at(AppPaths.device(plant.pump));
    await r.until(
      'a sample',
      () async =>
          (await r.app
                  .read(devicesRepositoryProvider)
                  .history(
                    plant.pump,
                    property: 'voltage',
                    from: DateTime.now().toUtc().subtract(
                      const Duration(hours: 1),
                    ),
                  ))
              .points
              .isNotEmpty,
    );
    r.app
        .read(routerProvider)
        .push<void>(AppPaths.deviceTrends(plant.pump, 'voltage'))
        .ignore();
    await r.see(find.byType(TrendChart));
    await r.shot('trends');
    await r.tapKey('segment.hour');
    await r.see(find.byType(TrendChart));
    await r.shot('trends-hour');
    r.app.read(routerProvider).go(AppPaths.devices);
    await r.settle();
    await r.tapKey('devices.alarmList');
    await r.at(AppPaths.alarms);
    await r.seeText(AlarmsStrings.of(r.context).title);
    await r.shot('alarms');
    await r.back();
    await r.at(AppPaths.devices);
  });

  await r.flow('a control asks first and is refused with the reason', () async {
    await _open(r, plant.gateway);
    await r.tapKey('device.${plant.pump}');
    await r.at(AppPaths.device(plant.pump));
    final relay = find.descendant(
      of: byKey('property.relay'),
      matching: find.byType(AppSwitch),
    );
    await r.reveal(relay);
    await r.tap(relay);
    await r.see(byKey('dialog.confirm'));
    await r.shot('control-confirm');
    await r.tapKey('dialog.confirm');
    await r.see(
      find.text(_words(r.context).failure('link_not_encrypted')),
      what: 'why the change was not applied',
    );
    await r.shot('control-refused');
  });

  await r.flow('a confirmed control reaches the meter', () async {
    final devices = r.app.read(devicesRepositoryProvider);
    await r.until(
      'the meter to report',
      () async => (await devices.shadow(plant.aerator)).reported['voltage'],
    );
    await _open(r, plant.openGateway);
    await r.tapKey('device.${plant.aerator}');
    await r.at(AppPaths.device(plant.aerator));
    final relay = find.descendant(
      of: byKey('property.relay'),
      matching: find.byType(AppSwitch),
    );
    await r.reveal(relay);
    final before = r.tester.widget<AppSwitch>(relay).value;
    await r.tap(relay);
    await r.tapKey('dialog.cancel');
    await r.gone(byKey('dialog.confirm'));
    expect(r.tester.widget<AppSwitch>(relay).value, before);
    await r.tap(relay);
    await r.tapKey('dialog.confirm');
    await r.until(
      'the meter to report the change',
      () async =>
          (await devices.shadow(plant.aerator)).reported['relay'] == !before,
    );
    await r.until(
      'the switch',
      () => r.tester.widget<AppSwitch>(relay).value != before,
    );
    await r.shot('control-done');
  });

  await r.flow('a product without a module', () async {
    await _open(r, plant.box);
    await r.see(byKey('property.level'));
    await r.shot('plain-product');
    final detail = await r.app.read(devicesRepositoryProvider).get(plant.box);
    expect(detail.display.module, 'generic');
    await r.back();
    await r.at(AppPaths.devices);
  });

  await r.flow('names come localised', () async {
    final strings = DevicesStrings.of(r.context);
    expect(strings.addDevice, isNotEmpty);
    final repository = r.app.read(devicesRepositoryProvider);
    final gateway = await repository.get(plant.gateway);
    expect(gateway.display.words.thing, '网关');
    final meter = await repository.get(plant.pump);
    for (final section in meter.display.sections!) {
      expect(section.title, isNot(anyOf('status', 'controls', 'actions')));
    }
  });
}
