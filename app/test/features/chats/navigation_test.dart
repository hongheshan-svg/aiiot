import 'package:aiiot_app/core/fake/fake_seed.dart';
import 'package:aiiot_app/core/routing/app_paths.dart';

import '../../support/harness.dart';

void main() => testNavigation(AppPaths.deviceSessions(FakeSeed.bearId), {
  AppPaths.sessionMessages(
    FakeSeed.bearId,
    '0193f9a0-2000-7000-8000-000000000001',
  ): [
    '聊了恐龙为什么会灭绝，还讲了一个睡前故事。',
  ],
});
