import 'package:aiiot_app/core/routing/app_paths.dart';

import '../../support/harness.dart';

void main() => testNavigation(AppPaths.profile, {
  AppPaths.editProfile: ['编辑资料'],
  AppPaths.settings: ['设置'],
  AppPaths.deleteAccount: ['设置', '注销账号'],
  AppPaths.legal: ['协议与支持'],
  AppPaths.login: ['退出登录'],
});
