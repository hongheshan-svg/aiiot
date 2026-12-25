import 'dart:io';

import 'package:aiiot_app/core/api/api.dart';
import 'package:aiiot_app/core/errors/error_messages.dart';
import 'package:aiiot_app/core/i18n/locales.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:yaml/yaml.dart';

/// Keeps the contract, the generated code and the error texts consistent.
void main() {
  final contract = loadYaml(
    File('../api/openapi/app-v1.yaml').readAsStringSync(),
  ) as YamlMap;
  final components = contract['components'] as YamlMap;
  final schemas = components['schemas'] as YamlMap;
  final codes = {
    ...((schemas['ErrorCode'] as YamlMap)['enum'] as YamlList).cast<String>(),
  };

  test('the generated client is current', () {
    expect({for (final value in ErrorCodeValue.values) value.value}, codes);
  });

  test('every error has a text in both languages', () {
    final expected = {...codes, ...ApiException.clientCodes};
    for (final language in appLocales) {
      expect(
        translatedErrorCodes(language.code),
        expected,
        reason: language.code,
      );
    }
  });

  test('operations list known codes for each error status they return', () {
    final used = <String>{};
    (contract['paths'] as YamlMap).forEach((path, item) {
      for (final method in ['get', 'post', 'put', 'patch', 'delete']) {
        final operation = (item as YamlMap)[method] as YamlMap?;
        if (operation == null) continue;
        final byStatus = operation['x-error-codes'] as YamlMap;
        final errorStatuses = (operation['responses'] as YamlMap).keys
            .cast<String>()
            .where((status) => !status.startsWith('2'));
        expect(byStatus.keys, unorderedEquals(errorStatuses), reason: '$path');
        for (final list in byStatus.values) {
          used.addAll((list as YamlList).cast<String>());
        }
      }
    });
    expect(used, codes);
  });

  test('the examples of the contract decode', () {
    Map<String, Object?> example(String schema) =>
        _plain(((schemas[schema] as YamlMap)['examples'] as YamlList).first)!
            as Map<String, Object?>;

    expect(Brand.fromJson(example('Brand')).name, '小伴');
    expect(TokenPair.fromJson(example('TokenPair')).user.email, isNull);
    expect(Device.fromJson(example('Device')).agent?.name, '故事熊');
    expect(
      ThingProperty.fromJson(example('ThingProperty')).type,
      ThingPropertyType.integer,
    );
    expect(
      DeviceShadow.fromJson(example('DeviceShadow')).desired['volume'],
      60,
    );
    expect(
      DeviceFirmware.fromJson(example('DeviceFirmware')).available?.version,
      '2.7.0',
    );
    expect(AgentPage.fromJson(example('AgentPage')).items, hasLength(1));
    expect(VoicePage.fromJson(example('VoicePage')).items, hasLength(1));
    expect(
      ChatSessionPage.fromJson(example('ChatSessionPage')).items,
      hasLength(1),
    );
    expect(
      ChatMessagePage.fromJson(example('ChatMessagePage')).items.single.role,
      ChatRole.assistant,
    );
  });

  test('unknown enum values and null or absent fields decode', () {
    final json =
        _plain(((schemas['Device'] as YamlMap)['examples'] as YamlList).first)!
            as Map<String, Object?>;
    final device = Device.fromJson(
      {...json, 'status': 'hibernating', 'agent': null, 'added_later': 1}
        ..remove('serial_number'),
    );
    expect(device.status, isA<DeviceStatusUnknown>());
    expect(device.agent, isNull);
    expect(device.serialNumber, isNull);
  });
}

/// YAML collections as the ones `jsonDecode` returns.
Object? _plain(Object? node) => switch (node) {
  YamlMap() => <String, Object?>{
    for (final entry in node.entries)
      entry.key as String: _plain(entry.value as Object?),
  },
  YamlList() => <Object?>[for (final Object? item in node) _plain(item)],
  _ => node,
};
