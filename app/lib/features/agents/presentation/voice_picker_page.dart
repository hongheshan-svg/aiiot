import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/audio/clip_player.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_icons.dart';
import '../../../core/widgets/app_scaffold.dart';
import '../../../core/widgets/cards.dart';
import '../../../core/widgets/message_view.dart';
import '../../../core/widgets/overlays.dart';
import '../agents_strings.dart';
import '../domain/agent_rules.dart';
import 'agent_widgets.dart';
import 'agents_providers.dart';

/// Pops with the id of the chosen voice, empty for the default one. Opened with
/// `?language=<tag>&voice=<id>`: the voices first shown and the one ticked.
class VoicePickerPage extends ConsumerStatefulWidget {
  const VoicePickerPage({super.key});

  @override
  ConsumerState<VoicePickerPage> createState() => _VoicePickerPageState();
}

class _VoicePickerPageState extends ConsumerState<VoicePickerPage> {
  /// Empty for every language.
  String? _language;
  String _selected = '';

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final query = GoRouterState.of(context).uri.queryParameters;
    _language ??= query['language'] ?? '';
    _selected = query['voice'] ?? '';
  }

  void _pick(String id) {
    unawaited(ref.read(clipPlayerProvider.notifier).stop());
    if (context.canPop()) context.pop(id);
  }

  void _show(String language) {
    unawaited(ref.read(clipPlayerProvider.notifier).stop());
    setState(() => _language = language);
  }

  Future<void> _chooseLanguage() async {
    final strings = AgentsStrings.of(context);
    final all = await ref.read(voicesProvider(null).future);
    if (!mounted) return;
    final languages = <String>{
      ...baseAgentLanguages,
      for (final voice in all) voice.language,
    };
    final chosen = await showAppSheet<String>(
      context,
      title: strings.language,
      builder: (context) => Column(
        children: [
          for (final language in ['', ...languages])
            ListRow(
              title: language.isEmpty
                  ? strings.allLanguages
                  : languageName(language),
              selected: language == _language,
              onTap: () => Navigator.of(context).pop(language),
            ),
        ],
      ),
    );
    if (chosen != null && mounted) _show(chosen);
  }

  @override
  Widget build(BuildContext context) {
    final strings = AgentsStrings.of(context);
    final language = _language!;
    final key = language.isEmpty ? null : language;
    final voices = ref.watch(voicesProvider(key));
    return AppScaffold(
      header: SubPageBar(title: strings.chooseVoice),
      body: switch (voices) {
        AsyncValue(:final value?) => AppRefresh(
          onRefresh: () async {
            try {
              final _ = await ref.refresh(voicesProvider(key).future);
            } on Exception catch (error) {
              if (context.mounted) showError(context, error);
            }
          },
          child: ListView(
            physics: const AlwaysScrollableScrollPhysics(),
            padding: const EdgeInsets.only(
              top: AppSpacing.xs,
              bottom: AppSpacing.xxl,
            ),
            children: [
              GroupCard(
                dividerIndent: AppSpacing.ml,
                children: [
                  ListRow(
                    title: strings.language,
                    value: key == null
                        ? strings.allLanguages
                        : languageName(key),
                    onTap: () => unawaited(_chooseLanguage()),
                  ),
                ],
              ),
              const SizedBox(height: AppSpacing.l),
              GroupCard(
                children: [
                  ListRow(
                    icon: AppIcons.volume,
                    title: strings.defaultVoice,
                    selected: _selected.isEmpty,
                    onTap: () => _pick(''),
                  ),
                  for (final voice in value)
                    ListRow(
                      key: ValueKey(voice.id),
                      icon: AppIcons.volume,
                      title: voice.name,
                      subtitle: voiceSummary(strings, voice),
                      trailingAction: true,
                      trailing: voiceSampleButton(context, voice),
                      selected: voice.id == _selected,
                      onTap: () => _pick(voice.id),
                    ),
                ],
              ),
              if (value.isEmpty)
                MessageView(
                  icon: AppIcons.volume,
                  message: strings.noVoices,
                  actionLabel: key == null ? null : strings.showAll,
                  onAction: () => _show(''),
                ),
            ],
          ),
        ),
        AsyncValue(error: _?, isLoading: false) => ErrorView(
          onRetry: () => ref.invalidate(voicesProvider(key)),
        ),
        _ => const LoadingView(),
      },
    );
  }
}
