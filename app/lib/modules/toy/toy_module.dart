import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/api/api.dart';
import '../../core/brand/brand_config.dart';
import '../../core/brand/brand_controller.dart';
import '../../core/i18n/formats.dart';
import '../../core/modules/device_strings.dart';
import '../../core/modules/product_module.dart';
import '../../core/modules/property_rows.dart';
import '../../core/routing/app_paths.dart';
import '../../core/routing/feature_routes.dart';
import '../../core/theme/tokens.dart';
import '../../core/widgets/app_icons.dart';
import '../../core/widgets/cards.dart';
import '../generic/generic_card.dart';
import 'agents/agents_routes.dart';
import 'agents/presentation/agents_page.dart';
import 'chats/chats_routes.dart';
import 'members/data/members_repository_provider.dart';
import 'members/members_routes.dart';
import 'toy_binding.dart';
import 'toy_body.dart';
import 'toy_card.dart';
import 'toy_paths.dart';
import 'toy_providers.dart';
import 'toy_strings.dart';
import 'voice_lock_page.dart';
import 'voices/data/voices_repository_provider.dart';
import 'voices/voices_routes.dart';
import 'wake/data/wake_providers.dart';
import 'wake/domain/wake_repository.dart';
import 'wake/presentation/wake_consent_page.dart';
import 'wake/presentation/wake_page.dart';
import 'wake/wake_strings.dart';

/// Talking toys: characters, conversations, voices and family members.
class ToyModule extends ProductModule {
  const ToyModule();

  static const _agents = AgentsRoutes();
  static const _chats = ChatsRoutes();
  static const _voices = VoicesRoutes();
  static const _members = MembersRoutes();

  @override
  Set<String> get names => const {'ai_toy'};

  @override
  AppIcons get icon => AppIcons.sparkle;

  @override
  IconTone get tone => IconTone.purple;

  @override
  bool get raisesAlarms => false;

  @override
  HomeCardSpan get span => HomeCardSpan.half;

  @override
  List<RouteBase> get root => [
    fullPage(
      ToyPaths.agents,
      (_) => const AgentsPage(),
      routes: _agents.routes,
    ),
    ..._voices.root,
    ..._members.root,
    // Wi-Fi setup is a step of adding a toy; this address leads there.
    GoRoute(
      path: ToyPaths.provisioning,
      redirect: (_, _) => '${AppPaths.bindDevice}?step=guide',
    ),
  ];

  @override
  List<RouteBase> get underDevice => [
    ..._chats.underDevice,
    fullPage(
      'voice-lock',
      (state) => VoiceLockPage(state.pathParameters['deviceId']!),
    ),
    fullPage(
      'wake-word',
      (state) => WakePage(state.pathParameters['deviceId']!),
      routes: [
        fullPage(
          'consent/:kind',
          (state) => WakeConsentPage(
            state.pathParameters['deviceId']!,
            state.pathParameters['kind'] == WakeConsentKind.recording.name
                ? WakeConsentKind.recording
                : WakeConsentKind.check,
          ),
        ),
      ],
    ),
  ];

  @override
  DeviceStrings strings(Locale locale, ProductDisplay display) =>
      locale.languageCode == 'zh'
      ? ToyDeviceStringsZh(DeviceWords.of(display))
      : ToyDeviceStringsEn(DeviceWords.of(display));

  @override
  Widget homeCard(BuildContext context, Device device, VoidCallback onTap) =>
      DeviceCard(
        device: device,
        strings: strings(Localizations.localeOf(context), device.display),
        onTap: onTap,
      );

  @override
  Widget homeRow(BuildContext context, Device device, VoidCallback onTap) =>
      GenericCard(
        device: device,
        strings: strings(Localizations.localeOf(context), device.display),
        icon: icon,
        tone: tone,
        onTap: onTap,
      );

  @override
  String? statusDetail(BuildContext context, DevicePageData page) {
    final battery = page.shadow?.reported['battery'];
    final property = page.property('battery');
    return property != null && battery is num
        ? page.strings.battery(formatAmount(context, property, battery))
        : null;
  }

  @override
  AppHalo halo({required bool awake}) => awake ? AppHalo.violet : AppHalo.off;

  @override
  Widget deviceHeader(BuildContext context, DevicePageData page) =>
      ToyHeader(page: page);

  @override
  Widget deviceBody(BuildContext context, DevicePageData page) =>
      ToyBody(page: page);

  @override
  Future<void> refreshDevice(WidgetRef ref, String deviceId) async {
    ref.invalidate(agentVoiceProvider);
    ref.invalidate(wakeProvider(deviceId));
  }

  @override
  List<Widget> accountRows(
    BuildContext context,
    WidgetRef ref, {
    required bool owned,
  }) {
    final strings = ToyStrings.of(context);
    final brand = ref.watch(brandProvider);
    // An entry stays while there is something to delete.
    final voices = ref.watch(clonedVoicesProvider).value?.length ?? 0;
    final members = ref.watch(membersProvider).value?.length ?? 0;
    final formats = AppFormats.of(context);
    return [
      if (voices > 0 || (owned && brand.has(BrandFeature.voiceClone)))
        ListRow(
          key: const Key('profile.voices'),
          icon: AppIcons.mic,
          tone: IconTone.green,
          title: strings.myVoices,
          value: voices == 0
              ? null
              : strings.voiceCount(formats.number(voices)),
          onTap: () => unawaited(context.push(ToyPaths.voices)),
        ),
      if (members > 0 || (owned && brand.has(BrandFeature.voiceprint)))
        ListRow(
          key: const Key('profile.members'),
          icon: AppIcons.user,
          title: strings.familyMembers,
          value: members == 0
              ? null
              : strings.memberCount(formats.number(members)),
          onTap: () => unawaited(context.push(ToyPaths.members)),
        ),
    ];
  }

  @override
  void refreshAccount(WidgetRef ref) {
    ref.invalidate(clonedVoicesProvider);
    ref.invalidate(membersProvider);
  }

  @override
  List<String> deletionNotes(BuildContext context, WidgetRef ref) => [
    // Said only when there is something of the kind.
    if ((ref.watch(clonedVoicesProvider).value?.isNotEmpty ?? false) ||
        (ref.watch(membersProvider).value?.isNotEmpty ?? false))
      ToyStrings.of(context).voiceData,
    if (ref.watch(keptRecordingsProvider(names.first)).value ?? false)
      WakeStrings.of(context).accountRecordings,
  ];

  @override
  List<String> unbindNotes(
    BuildContext context,
    WidgetRef ref,
    DeviceDetail device,
  ) {
    // Members are told of none, and theirs going deletes none.
    final count = ref.watch(wakeProvider(device.id)).value?.recording.count;
    return [
      if (count != null && count > 0)
        WakeStrings.of(context)
            .unbindRecordings(AppFormats.of(context).number(count)),
    ];
  }

  @override
  BindingGuide get bindingGuide => toyBindingGuide;
}
