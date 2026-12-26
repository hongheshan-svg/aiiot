// Alarm pushes. Nothing is delivered to the phone: the app's fake push gateway
// stands in for the push services, the server is the real one.

import 'package:aiiot_app/app/router.dart';
import 'package:aiiot_app/core/push/push_gateway.dart';
import 'package:aiiot_app/core/routing/app_paths.dart';
import 'package:aiiot_app/core/session/session_store.dart';
import 'package:aiiot_app/features/alarms/data/alarms_repository_provider.dart';
import 'package:aiiot_app/features/devices/devices_paths.dart';
import 'package:aiiot_app/features/push/data/push_providers.dart';
import 'package:aiiot_app/features/push/data/push_registrar.dart';
import 'package:flutter_test/flutter_test.dart';

import '../support/robot.dart';
import 'products.dart';

FakePushGateway _gateway(Robot r) =>
    r.app.read(pushGatewayProvider) as FakePushGateway;

Future<void> allowingPushes(Robot r) async {
  await r.flow('notifications are explained, then asked for', () async {
    await r.see(byKey('dialog.confirm'));
    expect(_gateway(r).asked, 0);
    await r.shot('push-explained');
    await r.tapKey('dialog.confirm');
    await r.gone(byKey('dialog.confirm'));
    expect(_gateway(r).asked, 1);
    final user = r.app.read(sessionStoreProvider).current!.user.id;
    await r.until(
      'the phone to be registered',
      () async => await r.app.read(pushRegistrarProvider).owner() == user,
    );
  });
}

Future<void> pushes(Robot r, Plant plant) async {
  Future<String> alarm() async =>
      (await r.app
              .read(alarmsRepositoryProvider)
              .list(active: true, deviceId: plant.pump))
          .items
          .first
          .id;
  Map<String, Object?> data(String id) => {
    'kind': 'alarm',
    'device_id': plant.pump,
    'alarm_id': id,
  };

  await r.flow('a tapped push and one in front open the alarm', () async {
    final id = await alarm();
    r.app.read(routerProvider).go(AppPaths.devices);
    await r.settle();
    _gateway(r).tap(data(id));
    await r.at(AppPaths.deviceAlarms(plant.pump));
    await r.see(byKey('alarm.highlighted'));
    await r.shot('push-opened');

    r.app.read(routerProvider).go(AppPaths.devices);
    await r.settle();
    _gateway(r).deliver(data(id));
    await r.see(byKey('push.banner.open'));
    await r.shot('push-banner');
    await r.tapKey('push.banner.open');
    await r.see(byKey('alarm.highlighted'));
  });

  await r.flow('notification settings and a muted device', () async {
    final repository = r.app.read(pushRepositoryProvider);
    r.app.read(routerProvider).go(DevicesPaths.info(plant.pump));
    await r.settle();
    await r.reveal(byKey('info.mute'));
    await r.tapKey('info.mute');
    await r.until(
      'the mute on the server',
      () async =>
          (await repository.preferences()).mutedDeviceIds.contains(plant.pump),
    );
    r.app.read(routerProvider).go(AppPaths.notifications);
    await r.settle();
    await r.tapKey('segment.critical');
    await r.until(
      'the level on the server',
      () async =>
          (await repository.preferences()).minSeverity.toJson() == 'critical',
    );
    await r.shot('notifications');
    await r.reveal(byKey('push.unmute.${plant.pump}'));
    await r.tapKey('push.unmute.${plant.pump}');
    await r.until(
      'the mute to be gone',
      () async => (await repository.preferences()).mutedDeviceIds.isEmpty,
    );
  });
}
