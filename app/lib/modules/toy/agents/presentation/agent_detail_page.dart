import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../../core/api/api.dart';
import '../../../../core/brand/brand_config.dart';
import '../../../../core/brand/brand_controller.dart';
import '../../../../core/errors/error_messages.dart';
import '../../../../core/i18n/core_strings.dart';
import '../../../../core/theme/tokens.dart';
import '../../../../core/widgets/app_scaffold.dart';
import '../../../../core/widgets/buttons.dart';
import '../../../../core/widgets/cards.dart';
import '../../../../core/widgets/message_view.dart';
import '../../../../features/devices/data/devices_repository_provider.dart';
import '../../toy_paths.dart';
import '../agents_strings.dart';
import '../domain/agent_rules.dart';
import 'agent_widgets.dart';
import 'agents_providers.dart';

/// One character. With `?device=<id>` it can be given to that toy.
class AgentDetailPage extends ConsumerStatefulWidget {
  const AgentDetailPage(this.agentId, {super.key});

  final String agentId;

  @override
  ConsumerState<AgentDetailPage> createState() => _AgentDetailPageState();
}

class _AgentDetailPageState extends ConsumerState<AgentDetailPage> {
  bool _busy = false;

  Future<void> _use(String deviceId) async {
    setState(() => _busy = true);
    final strings = AgentsStrings.of(context);
    final core = CoreStrings.of(context);
    try {
      await ref
          .read(devicesRepositoryProvider)
          .update(deviceId, agentId: widget.agentId);
      if (mounted) showMessage(context, strings.saved);
    } on ApiException catch (error) {
      if (mounted) {
        showMessage(
          context,
          error.code == ApiException.timeout
              ? core.resultUncertain
              : errorMessage(context, error),
        );
      }
    }
    if (!mounted) return;
    ref.invalidate(agentDeviceProvider(deviceId));
    setState(() => _busy = false);
  }

  void _toList() =>
      context.canPop() ? context.pop() : context.go(ToyPaths.agents);

  Future<void> _copy() async {
    final result = await context.push<Object?>(
      AgentLocations.createFrom(widget.agentId),
    );
    if (mounted && result != null) _toList();
  }

  Future<void> _delete() async {
    setState(() => _busy = true);
    final gone = await confirmDeleteAgent(context, ref, widget.agentId);
    if (!mounted) return;
    setState(() => _busy = false);
    if (gone) _toList();
  }

  Future<void> _edit() async {
    final result = await context.push<Object?>(
      ToyPaths.editAgent(widget.agentId),
    );
    if (!mounted) return;
    // The character no longer exists, or editing was switched off: back to the
    // list.
    if (result != null) {
      _toList();
    } else {
      ref.invalidate(agentProvider(widget.agentId));
    }
  }

  @override
  Widget build(BuildContext context) {
    final strings = AgentsStrings.of(context);
    final deviceId = GoRouterState.of(context).uri.queryParameters['device'];
    final agent = ref.watch(agentProvider(widget.agentId));
    final device = deviceId == null
        ? null
        : ref.watch(agentDeviceProvider(deviceId)).value;
    final value = agent.value;
    final custom = ref.watch(customAgentsProvider);
    final owner = device?.bindingRole == BindingRole.owner;
    final inUse = device?.agent?.id == widget.agentId;
    return AppScaffold(
      header: SubPageBar(title: strings.detail),
      body: switch (agent) {
        AsyncValue(:final value?) => _content(context, value),
        AsyncValue(:final error?, isLoading: false) => ErrorView(
          message: error is ApiException && error.status == 404
              ? errorMessage(context, error)
              : null,
          onRetry: () => ref.invalidate(agentProvider(widget.agentId)),
        ),
        _ => const LoadingView(),
      },
      bottom: value == null
          ? null
          : Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                if (device != null && owner)
                  AppButton(
                    key: const Key('agent.use'),
                    label: inUse ? strings.inUse : strings.use,
                    busy: _busy,
                    onPressed: inUse ? null : () => unawaited(_use(device.id)),
                  ),
                if (custom)
                  AppButton(
                    key: const Key('agent.editOrCopy'),
                    label: value.isTemplate ? strings.copy : strings.editAction,
                    kind: device != null && owner
                        ? AppButtonKind.quiet
                        : AppButtonKind.primary,
                    onPressed: () =>
                        unawaited(value.isTemplate ? _copy() : _edit()),
                  )
                else if (!value.isTemplate)
                  AppButton(
                    label: strings.delete,
                    kind: AppButtonKind.dangerText,
                    onPressed: _busy ? null : () => unawaited(_delete()),
                  ),
              ],
            ),
    );
  }

  Widget _content(BuildContext context, Agent agent) {
    final strings = AgentsStrings.of(context);
    final voices = ref.watch(voicesProvider(null));
    final voiceId = agent.voiceId;
    final cloning = ref.watch(brandProvider).has(BrandFeature.voiceClone);
    final voice = voices.value
        ?.where((v) => v.id == voiceId && usableVoice(v, cloning: cloning))
        .firstOrNull;
    final gone = voiceId != null && voices.hasValue && voice == null;
    final persona = agent.personaPrompt;
    return ListView(
      padding: const EdgeInsets.only(bottom: AppSpacing.xxl),
      children: [
        const SizedBox(height: AppSpacing.m),
        Center(
          child: UserAvatar(url: agent.avatarUrl, name: agent.name, size: 84),
        ),
        const SizedBox(height: AppSpacing.m),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: AppSpacing.note),
          child: Column(
            children: [
              Text(
                agent.name,
                style: context.text.section,
                textAlign: TextAlign.center,
              ),
              if (agent.description.isNotEmpty)
                Text(
                  agent.description,
                  style: context.text.regular,
                  textAlign: TextAlign.center,
                ),
            ],
          ),
        ),
        const SizedBox(height: AppSpacing.l),
        GroupCard(
          dividerIndent: AppSpacing.ml,
          children: [
            ListRow(
              title: strings.language,
              value: agent.language.isEmpty
                  ? strings.followsToy
                  : languageName(agent.language),
            ),
            ListRow(
              title: strings.voice,
              value: voiceId == null
                  ? strings.defaultVoice
                  : voice?.name ?? (gone ? strings.unavailableVoice : ''),
              trailingAction: true,
              trailing: voice == null
                  ? null
                  : voiceSampleButton(context, voice),
            ),
            ListRow(
              title: strings.memory,
              value: agent.memoryEnabled ? strings.memoryOn : strings.memoryOff,
            ),
          ],
        ),
        if (agent.greeting.isNotEmpty)
          AgentTextCard(label: strings.greeting, text: agent.greeting),
        if (persona != null && persona.isNotEmpty)
          AgentTextCard(label: strings.persona, text: persona),
      ],
    );
  }
}
