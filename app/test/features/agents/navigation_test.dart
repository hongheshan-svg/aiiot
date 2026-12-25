import 'package:aiiot_app/core/fake/fake_seed.dart';
import 'package:aiiot_app/modules/toy/toy_paths.dart';

import '../../support/harness.dart';

void main() {
  testNavigation(ToyPaths.agents, {
    ToyPaths.createAgent: ['新建角色'],
    ToyPaths.agent(FakeSeed.explorerId): ['小小探险家'],
    ToyPaths.editAgent(FakeSeed.explorerId): ['小小探险家', '编辑角色'],
  });
}
