import 'package:aiiot_app/app/push.dart';
import 'package:aiiot_app/core/config/app_config.dart';
import 'package:aiiot_app/core/push/push_gateway.dart';
import 'package:flutter_test/flutter_test.dart';

AppConfig _config(Backend backend) => AppConfig(
  backend: backend,
  apiBaseUrl: 'https://api.test',
  appKey: 'test-key',
);

void main() {
  test('the fake gateway never serves a real server in a release', () {
    for (final requested in [false, true]) {
      final gateway = buildPushGateway(
        _config(Backend.http),
        requested: requested,
        release: true,
      );
      expect(gateway, isA<UnavailablePushGateway>());
      expect(gateway.available, isFalse);
      expect(gateway.token, isNull);
    }
  });

  test('a real server gets it only when the build asks for it', () {
    expect(
      buildPushGateway(_config(Backend.http), release: false),
      isA<UnavailablePushGateway>(),
    );
    expect(
      buildPushGateway(_config(Backend.http), requested: true, release: false),
      isA<FakePushGateway>(),
    );
  });

  test('the fake backend comes with the fake gateway', () {
    expect(buildPushGateway(_config(Backend.fake)), isA<FakePushGateway>());
  });
}
