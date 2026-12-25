import 'package:aiiot_app/core/fake/fake_seed.dart';
import 'package:aiiot_app/core/routing/app_paths.dart';

import '../../support/harness.dart';

void main() => testNavigation(AppPaths.devices, {
  AppPaths.bindDevice: ['添加玩具'],
  AppPaths.provisioning: ['添加玩具', '去设置 Wi-Fi'],
  AppPaths.device(FakeSeed.bearId): ['小满的熊'],
  AppPaths.deviceServices(FakeSeed.bearId): ['小满的熊', '设备功能'],
  AppPaths.deviceFirmware(FakeSeed.bearId): ['小满的熊', '固件版本'],
  AppPaths.deviceSessions(FakeSeed.bearId): ['小满的熊', '对话记录'],
});
