import 'package:aiiot_app/core/fake/fake_seed.dart';
import 'package:aiiot_app/core/routing/app_paths.dart';
import 'package:aiiot_app/modules/toy/toy_paths.dart';

import '../../support/harness.dart';

void main() {
  testNavigation(AppPaths.profile, {
    ToyPaths.member(FakeSeed.adultMemberId): ['家庭成员', '妈妈'],
  });
}
