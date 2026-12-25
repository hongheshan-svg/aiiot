import 'package:go_router/go_router.dart';

import '../../core/routing/app_paths.dart';
import '../../core/routing/feature_routes.dart';
import 'presentation/record_voice_page.dart';
import 'presentation/voices_page.dart';

class VoicesRoutes extends FeatureRoutes {
  const VoicesRoutes();

  // Outside the tabs: opened from "me" and from the character editor.
  @override
  List<RouteBase> get root => [
    fullPage(
      AppPaths.voices,
      (_) => const VoicesPage(),
      routes: [fullPage('record', (_) => const RecordVoicePage())],
    ),
  ];
}
