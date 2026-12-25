import 'package:go_router/go_router.dart';

import '../../core/routing/app_paths.dart';
import '../../core/routing/feature_routes.dart';
import 'presentation/enrol_page.dart';
import 'presentation/member_page.dart';
import 'presentation/members_page.dart';

class MembersRoutes extends FeatureRoutes {
  const MembersRoutes();

  // Outside the tabs: opened from "me" and from a toy's voice lock.
  @override
  List<RouteBase> get root => [
    fullPage(
      AppPaths.members,
      (_) => const MembersPage(),
      routes: [
        fullPage(
          ':memberId',
          (state) => MemberDetailPage(state.pathParameters['memberId']!),
          routes: [
            fullPage(
              'enrol',
              (state) => EnrolPage(state.pathParameters['memberId']!),
            ),
          ],
        ),
      ],
    ),
  ];
}
