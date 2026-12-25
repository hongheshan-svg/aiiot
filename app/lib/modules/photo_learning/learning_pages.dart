import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/i18n/core_strings.dart';
import '../../core/i18n/formats.dart';
import '../../core/theme/tokens.dart';
import '../../core/widgets/app_icons.dart';
import '../../core/widgets/app_scaffold.dart';
import '../../core/widgets/cards.dart';
import '../../core/widgets/message_view.dart';
import 'learning_repository.dart';
import 'photo_learning_strings.dart';

final collectionProvider = FutureProvider.autoDispose
    .family<List<RecognisedThing>, String>(
      (ref, id) => ref.watch(learningRepositoryProvider).collection(id),
    );

final recordProvider = FutureProvider.autoDispose
    .family<List<LearningDay>, String>(
      (ref, id) => ref.watch(learningRepositoryProvider).record(id),
    );

/// Says that nothing here comes from a server.
class SampleNotice extends StatelessWidget {
  const SampleNotice({super.key});

  @override
  Widget build(BuildContext context) => AppCard(
    color: context.colors.warningTint,
    radius: AppRadii.banner,
    shadow: false,
    padding: const EdgeInsets.all(AppSpacing.m),
    child: Text(
      PhotoLearningStrings.of(context).demoData,
      style: context.text.small.copyWith(color: context.colors.warning),
    ),
  );
}

/// What the device has recognised.
class CollectionPage extends ConsumerWidget {
  const CollectionPage(this.deviceId, {super.key});

  final String deviceId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final strings = PhotoLearningStrings.of(context);
    final things = ref.watch(collectionProvider(deviceId));
    final language = Localizations.localeOf(context).languageCode;
    return AppScaffold(
      header: SubPageBar(title: strings.collection),
      body: switch (things) {
        AsyncValue(:final value?) => ListView(
          padding: const EdgeInsets.symmetric(vertical: AppSpacing.m),
          children: [
            const SampleNotice(),
            const SizedBox(height: AppSpacing.m),
            if (value.isEmpty)
              MessageView(icon: AppIcons.scan, message: strings.emptyCollection)
            else
              GroupCard(
                children: [
                  for (final thing in value)
                    ListRow(
                      icon: thing.icon,
                      tone: IconTone.purple,
                      title: thing.name[language] ?? thing.name['en']!,
                      subtitle: strings.seen(
                        thing.times,
                        relativeTime(context, thing.firstAt),
                      ),
                    ),
                ],
              ),
          ],
        ),
        AsyncValue(error: _?) => ErrorView(
          onRetry: () => ref.invalidate(collectionProvider(deviceId)),
        ),
        _ => const LoadingView(),
      },
    );
  }
}

/// How the device was used, day by day.
class LearningRecordPage extends ConsumerWidget {
  const LearningRecordPage(this.deviceId, {super.key});

  final String deviceId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final strings = PhotoLearningStrings.of(context);
    final record = ref.watch(recordProvider(deviceId));
    return AppScaffold(
      header: SubPageBar(title: strings.learningRecord),
      body: switch (record) {
        AsyncValue(:final value?) => ListView(
          padding: const EdgeInsets.symmetric(vertical: AppSpacing.m),
          children: [
            const SampleNotice(),
            const SizedBox(height: AppSpacing.m),
            if (value.isEmpty)
              MessageView(icon: AppIcons.clock, message: strings.emptyRecord)
            else
              GroupCard(
                dividerIndent: AppSpacing.ml,
                children: [
                  for (final day in value)
                    ListRow(
                      title: AppFormats.of(context).date(day.day),
                      subtitle: strings.day(
                        day.photos,
                        day.newThings,
                        day.minutes,
                      ),
                    ),
                ],
              ),
          ],
        ),
        AsyncValue(error: _?) => ErrorView(
          onRetry: () => ref.invalidate(recordProvider(deviceId)),
        ),
        _ => const LoadingView(),
      },
    );
  }
}
