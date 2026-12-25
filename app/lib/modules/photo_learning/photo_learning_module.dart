import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/modules/product_module.dart';
import '../../core/routing/app_paths.dart';
import '../../core/routing/feature_routes.dart';
import '../../core/routing/open_from_device.dart';
import '../../core/theme/tokens.dart';
import '../../core/widgets/app_icons.dart';
import '../../core/widgets/cards.dart';
import '../generic/generic_body.dart';
import '../generic/generic_module.dart';
import 'learning_pages.dart';
import 'photo_learning_strings.dart';

/// The AI photo-learning device. It has no backend yet: the pages show made-up
/// data, and the module is registered with the fake backend only.
class PhotoLearningModule extends GenericModule {
  const PhotoLearningModule();

  @override
  Set<String> get names => const {'photo_learning'};

  @override
  AppIcons get icon => AppIcons.scan;

  @override
  IconTone get tone => IconTone.purple;

  @override
  bool get raisesAlarms => false;

  @override
  List<RouteBase> get underDevice => [
    fullPage(
      'collection',
      (state) => CollectionPage(state.pathParameters['deviceId']!),
    ),
    fullPage(
      'learning',
      (state) => LearningRecordPage(state.pathParameters['deviceId']!),
    ),
  ];

  @override
  Widget deviceBody(BuildContext context, DevicePageData page) {
    final strings = PhotoLearningStrings.of(context);
    final device = page.device;
    void open(String name) => openFromDevice(
      context,
      '${AppPaths.device(device.id)}/$name',
      behindGateway: device.parentId != null,
    );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        const SampleNotice(),
        const SizedBox(height: AppSpacing.m),
        GroupCard(
          children: [
            ListRow(
              key: const Key('detail.collection'),
              title: strings.collection,
              icon: AppIcons.sparkle,
              tone: IconTone.purple,
              onTap: () => open('collection'),
            ),
            ListRow(
              key: const Key('detail.learning'),
              title: strings.learningRecord,
              icon: AppIcons.clock,
              tone: IconTone.orange,
              onTap: () => open('learning'),
            ),
          ],
        ),
        GenericBody(page: page),
      ],
    );
  }
}
