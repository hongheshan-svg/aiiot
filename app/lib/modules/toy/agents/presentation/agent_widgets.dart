import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../../../core/api/api.dart';
import '../../../../core/audio/clip_play_button.dart';
import '../../../../core/brand/brand_config.dart';
import '../../../../core/brand/brand_controller.dart';
import '../../../../core/errors/error_messages.dart';
import '../../../../core/i18n/core_strings.dart';
import '../../../../core/theme/tokens.dart';
import '../../../../core/widgets/app_icons.dart';
import '../../../../core/widgets/cards.dart';
import '../../../../core/widgets/overlays.dart';
import '../agents_strings.dart';
import '../data/agents_repository_provider.dart';

/// Where this feature opens its own pages.
abstract final class AgentLocations {
  static String detail(String agentId, {String? deviceId}) => Uri(
    path: '/agents/$agentId',
    queryParameters: deviceId == null ? null : {'device': deviceId},
  ).toString();

  static String createFrom(String templateId) => Uri(
    path: '/agents/new',
    queryParameters: {'from': templateId},
  ).toString();

  static String voices({required String language, required String voiceId}) =>
      Uri(
        path: '/agents/voices',
        queryParameters: {'language': language, 'voice': voiceId},
      ).toString();
}

/// The picture of a character, or the icon of its position in the list.
class AgentLeading extends StatelessWidget {
  const AgentLeading(this.agent, this.index, {super.key});

  final Agent agent;
  final int index;

  static const _icons = [
    (AppIcons.chat, IconTone.blue),
    (AppIcons.file, IconTone.orange),
    (AppIcons.bulb, IconTone.yellow),
    (AppIcons.mic, IconTone.green),
    (AppIcons.moon, IconTone.purple),
    (AppIcons.sparkle, IconTone.red),
    (AppIcons.grid, IconTone.blue),
    (AppIcons.sun, IconTone.orange),
    (AppIcons.gauge, IconTone.green),
    (AppIcons.home, IconTone.purple),
  ];

  @override
  Widget build(BuildContext context) {
    final url = agent.avatarUrl;
    if (url != null && url.isNotEmpty) {
      return UserAvatar(url: url, name: agent.name, size: AppSizes.rowCircle);
    }
    final (icon, tone) = _icons[index % _icons.length];
    return IconCircle(icon, tone: tone);
  }
}

/// The button playing a voice's sample; nothing for a voice without one.
Widget? voiceSampleButton(BuildContext context, Voice voice) {
  final url = voice.sampleUrl;
  final source = url == null || url.isEmpty ? null : Uri.tryParse(url);
  if (source == null) return null;
  final strings = AgentsStrings.of(context);
  return ClipPlayButton(
    key: ValueKey('play-${voice.id}'),
    id: 'voice:${voice.id}',
    source: source,
    playLabel: '${strings.play} ${voice.name}',
    stopLabel: '${strings.stop} ${voice.name}',
    failureMessage: strings.cannotPlay,
  );
}

/// "Female · Warm · Story time", with a note when there is nothing to play.
String voiceSummary(AgentsStrings strings, Voice voice) => [
  if (voice.gender == VoiceGender.female) strings.female,
  if (voice.gender == VoiceGender.male) strings.male,
  if (voice.gender == VoiceGender.child) strings.child,
  if (voice.gender == VoiceGender.neutral) strings.neutral,
  ...voice.tags,
  if (voice.sampleUrl == null || voice.sampleUrl!.isEmpty) strings.noSample,
].join(' · ');

/// A card of text under its label.
class AgentTextCard extends StatelessWidget {
  const AgentTextCard({required this.label, required this.text, super.key});

  final String label;
  final String text;

  @override
  Widget build(BuildContext context) => AppCard(
    margin: const EdgeInsets.fromLTRB(
      AppSpacing.page,
      AppSpacing.m,
      AppSpacing.page,
      0,
    ),
    child: SizedBox(
      width: double.infinity,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(label, style: context.text.small),
          const SizedBox(height: AppSpacing.xxs),
          Text(text, style: context.text.regular),
        ],
      ),
    ),
  );
}

/// Whether [voice] can be heard from a character now.
bool usableVoice(Voice voice, {required bool cloning}) =>
    voice.kind != VoiceKind.cloned ||
    (cloning && voice.status == VoiceStatus.ready);

/// Whether the brand lets the user create characters and change their own.
final customAgentsProvider = Provider.autoDispose<bool>(
  (ref) => ref.watch(brandProvider).has(BrandFeature.customAgents),
);

/// Asks, then deletes one of the user's own characters. True when it is gone.
Future<bool> confirmDeleteAgent(
  BuildContext context,
  WidgetRef ref,
  String agentId,
) async {
  final strings = AgentsStrings.of(context);
  final core = CoreStrings.of(context);
  final confirmed = await showConfirmDialog(
    context,
    title: strings.deleteTitle,
    message: strings.deleteMessage,
    confirmLabel: core.delete,
    destructive: true,
  );
  if (!confirmed || !context.mounted) return false;
  final overlay = Overlay.of(context, rootOverlay: true);
  try {
    await ref.read(agentsRepositoryProvider).delete(agentId);
    showMessageOn(overlay, strings.deleted);
    return true;
  } on ApiException catch (error) {
    if (context.mounted) {
      showMessage(
        context,
        error.code == ApiException.timeout
            ? core.resultUncertain
            : errorMessage(context, error),
      );
    }
    return false;
  }
}
