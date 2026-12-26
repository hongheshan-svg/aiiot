import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/push/push_gateway.dart';
import '../../../core/routing/app_paths.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_scaffold.dart';
import '../../../core/widgets/buttons.dart';
import '../../../core/widgets/cards.dart';
import '../../../core/widgets/controls.dart';
import '../../../core/widgets/message_view.dart';
import '../../devices/data/devices_repository_provider.dart';
import '../data/push_providers.dart';
import '../push_strings.dart';
import 'ask_permission.dart';

/// The name of a muted device, or null when it cannot be read.
final _mutedNameProvider = FutureProvider.autoDispose.family<String?, String>((
  ref,
  id,
) async {
  try {
    return (await ref.watch(devicesRepositoryProvider).get(id)).name;
  } on ApiException {
    return null;
  }
});

/// What is pushed to the account, and whether this phone allows it.
class NotificationsPage extends ConsumerWidget {
  const NotificationsPage({super.key});

  Future<void> _try(BuildContext context, Future<void> change) async {
    try {
      await change;
    } on ApiException catch (error) {
      if (context.mounted) showError(context, error);
    }
  }

  Future<void> _pickTime(
    BuildContext context,
    WidgetRef ref,
    String current,
    PushPreferencesUpdate Function(String) update,
  ) async {
    final [hour, minute] = current.split(':').map(int.parse).toList();
    final controller = ref.read(pushPreferencesProvider.notifier);
    final picked = await showTimePicker(
      context: context,
      initialTime: TimeOfDay(hour: hour, minute: minute),
      builder: (context, child) => MediaQuery(
        data: MediaQuery.of(context).copyWith(alwaysUse24HourFormat: true),
        child: child!,
      ),
    );
    if (picked == null || !context.mounted) return;
    String two(int value) => '$value'.padLeft(2, '0');
    await _try(
      context,
      controller.change(update('${two(picked.hour)}:${two(picked.minute)}')),
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final strings = PushStrings.of(context);
    final preferences = ref.watch(pushPreferencesProvider);
    return AppScaffold(
      header: SubPageBar(title: strings.title),
      body: switch (preferences) {
        AsyncValue(:final value?) => _content(context, ref, value),
        AsyncValue(error: _?, isLoading: false) => ErrorView(
          onRetry: () => ref.invalidate(pushPreferencesProvider),
        ),
        _ => const LoadingView(),
      },
    );
  }

  Widget _content(BuildContext context, WidgetRef ref, PushPreferences value) {
    final strings = PushStrings.of(context);
    final available = ref.watch(pushGatewayProvider).available;
    final permission = available
        ? ref.watch(pushPermissionProvider).value
        : null;
    final controller = ref.read(pushPreferencesProvider.notifier);
    void change(PushPreferencesUpdate update) =>
        unawaited(_try(context, controller.change(update)));
    Widget note(String text) => Padding(
      padding: const EdgeInsets.fromLTRB(
        AppSpacing.note,
        AppSpacing.xs,
        AppSpacing.note,
        0,
      ),
      child: Text(text, style: context.text.small),
    );

    Future<void> enable(bool on) async {
      await _try(
        context,
        controller.change(PushPreferencesUpdate(enabled: on)),
      );
      // Never true where the app cannot receive: there is no permission.
      if (on && permission == PushPermission.notAsked && context.mounted) {
        await askForPushes(context, ref);
      }
    }

    return ListView(
      padding: const EdgeInsets.only(bottom: AppSpacing.xxl),
      children: [
        if (!available) ...[
          NoticeCard(
            key: const Key('push.unavailable'),
            title: strings.unavailable,
            message: strings.unavailableMessage,
          ),
          const SizedBox(height: AppSpacing.m),
        ] else if (value.enabled && permission == PushPermission.notAsked) ...[
          NoticeCard(
            key: const Key('push.notAllowed'),
            title: strings.notAllowed,
            message: strings.notAllowedMessage,
            actionLabel: strings.allow,
            onAction: () => unawaited(askForPushes(context, ref)),
          ),
          const SizedBox(height: AppSpacing.m),
        ] else if (value.enabled && permission == PushPermission.denied) ...[
          NoticeCard(
            key: const Key('push.denied'),
            title: strings.denied,
            message: strings.deniedMessage,
            actionLabel: strings.openSettings,
            onAction: () =>
                unawaited(ref.read(pushGatewayProvider).openSystemSettings()),
          ),
          const SizedBox(height: AppSpacing.m),
        ],
        GroupCard(
          dividerIndent: AppSpacing.ml,
          children: [
            ListRow(
              title: strings.enabled,
              subtitle: strings.enabledNote,
              trailing: AppSwitch(
                key: const Key('push.enabled'),
                value: value.enabled,
                semanticLabel: strings.enabled,
                onChanged: (on) => unawaited(enable(on)),
              ),
            ),
          ],
        ),
        if (value.enabled) ...[
          SectionHeader(strings.severityTitle),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: AppSpacing.page),
            child: SegmentedControl<String>(
              segments: {
                for (final level in PushPreferencesMinSeverityValue.values)
                  level.value: strings.severityChoice(level.value),
              },
              selected: value.minSeverity.toJson(),
              onChanged: (code) => change(
                PushPreferencesUpdate(
                  minSeverity: PushPreferencesUpdateMinSeverity.fromJson(code),
                ),
              ),
            ),
          ),
          const SizedBox(height: AppSpacing.l),
          GroupCard(
            dividerIndent: AppSpacing.ml,
            children: [
              ListRow(
                title: strings.quiet,
                trailing: AppSwitch(
                  key: const Key('push.quiet'),
                  value: value.quietHours.enabled,
                  semanticLabel: strings.quiet,
                  onChanged: (on) => change(
                    const PushPreferencesUpdate().copyWith(
                      quietHours: PushPreferencesUpdateQuietHours(enabled: on),
                    ),
                  ),
                ),
              ),
              if (value.quietHours.enabled) ...[
                ListRow(
                  key: const Key('push.quiet.start'),
                  title: strings.quietStart,
                  value: value.quietHours.start,
                  onTap: () => unawaited(
                    _pickTime(
                      context,
                      ref,
                      value.quietHours.start,
                      (time) => const PushPreferencesUpdate().copyWith(
                        quietHours: PushPreferencesUpdateQuietHours(
                          start: time,
                        ),
                      ),
                    ),
                  ),
                ),
                ListRow(
                  key: const Key('push.quiet.end'),
                  title: strings.quietEnd,
                  value: value.quietHours.end,
                  onTap: () => unawaited(
                    _pickTime(
                      context,
                      ref,
                      value.quietHours.end,
                      (time) => const PushPreferencesUpdate().copyWith(
                        quietHours: PushPreferencesUpdateQuietHours(end: time),
                      ),
                    ),
                  ),
                ),
                ListRow(
                  key: const Key('push.timeZone'),
                  title: strings.timeZone,
                  value: value.timezone ?? strings.followPhone,
                  onTap: () => context.go(AppPaths.notificationTimeZone),
                ),
              ],
            ],
          ),
          note(strings.quietNote),
          if (value.quietHours.enabled &&
              value.quietHours.start == value.quietHours.end)
            note(strings.quietNone),
        ],
        SectionHeader(strings.muted),
        if (value.mutedDeviceIds.isEmpty)
          note(strings.mutedNone)
        else
          GroupCard(
            dividerIndent: AppSpacing.ml,
            children: [
              for (final id in value.mutedDeviceIds)
                ListRow(
                  key: ValueKey('push.muted.$id'),
                  title:
                      ref.watch(_mutedNameProvider(id)).value ??
                      strings.unnamedDevice,
                  trailingAction: true,
                  trailing: TextLink(
                    key: ValueKey('push.unmute.$id'),
                    label: strings.unmute,
                    onPressed: () => unawaited(
                      _try(context, controller.setMuted(id, muted: false)),
                    ),
                  ),
                ),
            ],
          ),
      ],
    );
  }
}
