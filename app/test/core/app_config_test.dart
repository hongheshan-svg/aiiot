import 'package:aiiot_app/core/config/app_config.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  test('a release build uses the server unless told otherwise', () {
    expect(AppConfig.resolveBackend('', release: true), Backend.http);
    expect(AppConfig.resolveBackend('', release: false), Backend.fake);
    expect(AppConfig.resolveBackend('fake', release: true), Backend.fake);
    expect(AppConfig.resolveBackend('http', release: false), Backend.http);
    expect(
      () => AppConfig.resolveBackend('mock', release: true),
      throwsArgumentError,
    );
  });
}
