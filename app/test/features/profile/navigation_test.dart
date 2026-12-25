import 'package:aiiot_app/core/routing/app_paths.dart';

import '../../support/harness.dart';

void main() => testNavigation(AppPaths.profile, {
  AppPaths.editProfile: ['小满妈妈'],
  AppPaths.settings: ['通用设置'],
  AppPaths.legal: ['关于'],
  AppPaths.deleteAccount: ['小满妈妈', '注销账号'],
  AppPaths.login: ['小满妈妈', '退出账号', '确定'],
});
