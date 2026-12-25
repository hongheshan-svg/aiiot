import 'package:aiiot_app/core/fake/fake_seed.dart';
import 'package:aiiot_app/core/routing/app_paths.dart';
import 'package:aiiot_app/modules/toy/toy_paths.dart';

import '../../support/harness.dart';

// Adding a toy opens from the round button, which the flow tests cover.
void main() => testNavigation(AppPaths.devices, {
  AppPaths.device(FakeSeed.bearId): ['小满的熊'],
  AppPaths.deviceServices(FakeSeed.bearId): ['小满的熊', '设备功能'],
  AppPaths.deviceFirmware(FakeSeed.bearId): ['小满的熊', '固件版本'],
  ToyPaths.sessions(FakeSeed.bearId): ['小满的熊', '聊天记录'],
});
