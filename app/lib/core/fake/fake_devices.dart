/// Reading and removing the devices of the fake backend, as the server does.
library;

import '../api/generated/app_api.dart';
import '../errors/api_exception.dart';
import 'fake_backend.dart';
import 'fake_text.dart';

/// A claim code as the server compares it.
String normalizeClaimCode(String code) => code
    .toUpperCase()
    .replaceAll(RegExp('[^0-9A-Z]'), '')
    .replaceAll('O', '0')
    .replaceAll(RegExp('[IL]'), '1');

extension FakeDevices on FakeBackend {
  String _text(String text) => fakeText(text, language);

  /// Those behind the gateway [id].
  List<FakeDevice> behind(FakeAccount account, String id) => [
    for (final device in account.devices)
      if (device.detail.parentId == id) device,
  ];

  /// Those of the home list: not behind a gateway.
  List<FakeDevice> homeDevices(FakeAccount account) => [
    for (final device in account.devices)
      if (device.detail.parentId == null) device,
  ];

  /// Alarms of [id] and of the devices behind it, newest first.
  List<Alarm> alarmsOf(FakeAccount account, String? id) {
    final ids = id == null
        ? null
        : {id, for (final d in behind(account, id)) d.detail.id};
    return [
      for (final alarm in account.alarms)
        if (ids == null || ids.contains(alarm.deviceId)) localizedAlarm(alarm),
    ]..sort((a, b) => b.firstAt.compareTo(a.firstAt));
  }

  Alarm localizedAlarm(Alarm alarm) => alarm.copyWith(
    deviceName: _text(alarm.deviceName),
    propertyName: _text(alarm.propertyName),
  );

  ThingProperty _property(ThingProperty property) => property.copyWith(
    name: _text(property.name),
    unit: property.unit == null ? null : _text(property.unit!),
    options: property.options == null
        ? null
        : [
            for (final option in property.options!)
              option.copyWith(name: _text(option.name)),
          ],
  );

  ThingService localizedService(ThingService service) => service.copyWith(
    name: _text(service.name),
    description: service.description == null
        ? null
        : _text(service.description!),
    inputSchema: {
      ...service.inputSchema,
      if (service.inputSchema['properties'] case final Map<String, Object?> all)
        'properties': {
          for (final MapEntry(:key, :value) in all.entries)
            key: value is Map<String, Object?> && value['title'] is String
                ? {...value, 'title': _text(value['title']! as String)}
                : value,
        },
    },
  );

  /// The detail of [device] with what the server adds when it is read.
  DeviceDetail detailOf(FakeAccount account, FakeDevice device) {
    final detail = device.detail;
    final children = behind(account, detail.id);
    final ids = {detail.id, for (final child in children) child.detail.id};
    final active = [
      for (final alarm in account.alarms)
        if (alarm.active && ids.contains(alarm.deviceId)) alarm,
    ];
    DeviceAlarmSeverity? worst;
    for (final (severity, shown) in [
      (AlarmSeverity.info, DeviceAlarmSeverity.info),
      (AlarmSeverity.warning, DeviceAlarmSeverity.warning),
      (AlarmSeverity.critical, DeviceAlarmSeverity.critical),
    ]) {
      if (active.any((alarm) => alarm.severity == severity)) worst = shown;
    }
    final display = detail.display;
    return detail.copyWith(
      name: _text(detail.name),
      voiceLock: voiceprint ? detail.voiceLock : VoiceLock.off,
      product: detail.product.copyWith(name: _text(detail.product.name)),
      childCount: children.length,
      activeAlarms: active.length,
      alarmSeverity: worst,
      values: [
        for (final property in display.card)
          if (device.shadow.reported[property.id] case final value?)
            LatestValue(
              property: property.id,
              value: value,
              at: device.shadow.updatedAt,
              quality: device.quality[property.id] ?? 'good',
            ),
      ],
      properties: [for (final p in detail.properties) _property(p)],
      display: display.copyWith(
        words: ProductWords(
          thing: _text(display.words.thing),
          bind: _text(display.words.bind),
          unbind: _text(display.words.unbind),
        ),
        card: [for (final p in display.card) _property(p)],
        sections: [
          for (final section in display.sections ?? const <DisplaySection>[])
            section.copyWith(title: _text(section.title)),
        ],
      ),
    );
  }

  /// The list form of [detailOf].
  Device summaryOf(FakeAccount account, FakeDevice device) {
    final d = detailOf(account, device);
    return Device(
      id: d.id,
      name: d.name,
      status: d.status,
      online: d.online,
      lastSeenAt: d.lastSeenAt,
      bindingRole: d.bindingRole,
      product: d.product,
      agent: d.agent,
      voiceLock: d.voiceLock,
      deviceKey: d.deviceKey,
      serialNumber: d.serialNumber,
      firmwareVersion: d.firmwareVersion,
      boardType: d.boardType,
      activatedAt: d.activatedAt,
      createdAt: d.createdAt,
      parentId: d.parentId,
      address: d.address,
      childCount: d.childCount,
      display: d.display.copyWith(sections: null),
      values: d.values,
      activeAlarms: d.activeAlarms,
      alarmSeverity: d.alarmSeverity,
    );
  }

  /// Takes [device] and what is behind it out of the account.
  void remove(FakeAccount account, FakeDevice device) {
    if (device.detail.parentId != null) {
      throw ApiException.known(ErrorCode.deviceBoundThroughGateway, 409);
    }
    final gone = {device, ...behind(account, device.detail.id)};
    final ids = {for (final d in gone) d.detail.id};
    account.devices.removeWhere(gone.contains);
    account.sessions.removeWhere((session) => ids.contains(session.deviceId));
    account.alarms.removeWhere((alarm) => ids.contains(alarm.deviceId));
    account.push = account.push.copyWith(
      mutedDeviceIds: [
        for (final id in account.push.mutedDeviceIds)
          if (!ids.contains(id)) id,
      ],
    );
  }
}
