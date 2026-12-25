import 'package:aiiot_app/core/routing/app_paths.dart';
import 'package:aiiot_app/modules/toy/toy_paths.dart';

import '../../support/harness.dart';

void main() {
  testNavigation(AppPaths.profile, {
    ToyPaths.voices: ['我的声音'],
  });
}
