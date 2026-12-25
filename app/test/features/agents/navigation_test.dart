import 'package:aiiot_app/core/fake/fake_seed.dart';
import 'package:aiiot_app/core/routing/app_paths.dart';

import '../../support/harness.dart';

void main() {
  testNavigation(AppPaths.agents, {
    AppPaths.createAgent: ['新建角色'],
    AppPaths.agent(FakeSeed.explorerId): ['小小探险家'],
    AppPaths.editAgent(FakeSeed.explorerId): ['小小探险家', '编辑角色'],
  });
}
