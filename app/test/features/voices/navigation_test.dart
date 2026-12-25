import 'package:aiiot_app/core/routing/app_paths.dart';

import '../../support/harness.dart';

void main() {
  testNavigation(AppPaths.profile, {
    AppPaths.voices: ['我的声音'],
  });
}
