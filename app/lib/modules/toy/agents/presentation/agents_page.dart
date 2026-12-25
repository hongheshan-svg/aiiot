import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../../core/api/api.dart';
import '../../../../core/brand/brand_config.dart';
import '../../../../core/brand/brand_controller.dart';
import '../../../../core/errors/error_messages.dart';
import '../../../../core/i18n/core_strings.dart';
import '../../../../core/paging/paged_notifier.dart';
import '../../../../core/theme/tokens.dart';
import '../../../../core/widgets/app_icons.dart';
import '../../../../core/widgets/app_scaffold.dart';
import '../../../../core/widgets/buttons.dart';
import '../../../../core/widgets/cards.dart';
import '../../../../core/widgets/message_view.dart';
import '../../../../features/devices/data/devices_repository_provider.dart';
import '../../toy_paths.dart';
import '../agents_strings.dart';
import 'agent_widgets.dart';
import 'agents_providers.dart';

/// Built-in characters and the user's own. Opened with `?device=<id>`, tapping
/// one gives it to that toy.
class AgentsPage extends ConsumerStatefulWidget {
  const AgentsPage({super.key});

  @override
  ConsumerState<AgentsPage> createState() => _AgentsPageState();
}

class _AgentsPageState extends ConsumerState<AgentsPage> {
  static const _templates = AgentScope.template;
  static const _mine = AgentScope.mine;

  String? _deviceId;

  /// The character being given to the toy.
  String? _choosing;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _deviceId = GoRouterState.of(context).uri.queryParameters['device'];
  }

  Future<void> _refresh() async {
    try {
      final device = _deviceId;
      await Future.wait([
        ref.read(agentListProvider(_templates).notifier).refresh(),
        ref.read(agentListProvider(_mine).notifier).refresh(),
        if (device != null)
          ref.refresh(agentDeviceProvider(device).future).then((_) {}),
      ]);
    } on ApiException catch (error) {
      if (mounted) showError(context, error);
    }
  }

  /// Opens a page of this feature and reloads when it is closed.
  Future<void> _open(String location) async {
    await context.push<Object?>(location);
    if (mounted) await _refresh();
  }

  Future<void> _delete(Agent agent) async {
    if (await confirmDeleteAgent(context, ref, agent.id) && mounted) {
      await _refresh();
    }
  }

  Future<void> _choose(String deviceId, Agent agent) async {
    if (_choosing != null) return;
    setState(() => _choosing = agent.id);
    final strings = AgentsStrings.of(context);
    final core = CoreStrings.of(context);
    try {
      await ref
          .read(devicesRepositoryProvider)
          .update(deviceId, agentId: agent.id);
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
    // Shows what the server has now, whatever happened.
    try {
      final _ = await ref.refresh(agentDeviceProvider(deviceId).future);
    } on ApiException catch (error) {
      debugPrint('Could not reload the toy: $error');
    }
    if (mounted) setState(() => _choosing = null);
  }

  @override
  Widget build(BuildContext context) {
    final strings = AgentsStrings.of(context);
    final deviceId = _deviceId;
    final templates = ref.watch(agentListProvider(_templates));
    final mine = ref.watch(agentListProvider(_mine));
    final device = deviceId == null
        ? null
        : ref.watch(agentDeviceProvider(deviceId));
    final values = [templates, mine, ?device];
    final Widget body;
    if (values.every((value) => value.hasValue)) {
      body = _list(context, templates.value!, mine.value!, device?.value);
    } else if (values.any((value) => value.hasError && !value.isLoading)) {
      final error = values.map((value) => value.error).nonNulls.first;
      body = ErrorView(
        message: error is ApiException && error.status == 404
            ? errorMessage(context, error)
            : null,
        onRetry: () {
          ref.invalidate(agentListProvider);
          ref.invalidate(agentDeviceProvider);
        },
      );
    } else {
      body = const LoadingView();
    }
    return AppScaffold(
      header: SubPageBar(title: strings.title),
      body: body,
    );
  }

  Widget _list(
    BuildContext context,
    Paged<Agent> templates,
    Paged<Agent> mine,
    DeviceDetail? device,
  ) {
    final strings = AgentsStrings.of(context);
    final custom = ref.watch(customAgentsProvider);
    final current = device?.agent?.id;
    final cloning = ref.watch(brandProvider).has(BrandFeature.voiceClone);
    // The user's voices that the current character may be using.
    final own = {
      if (cloning && current != null)
        for (final voice
            in ref.watch(voicesProvider(null)).value ?? const <Voice>[])
          if (voice.kind == VoiceKind.cloned) voice.id,
    };
    final owner = device == null || device.bindingRole == BindingRole.owner;

    Widget row(Agent agent, int index, Widget? action) {
      final busy = _choosing == agent.id;
      return ListRow(
        key: ValueKey(agent.id),
        leading: AgentLeading(agent, index),
        title: agent.name,
        subtitle: agent.id == current && own.contains(agent.voiceId)
            ? [
                if (agent.description.isNotEmpty) agent.description,
                strings.myVoice,
              ].join(' · ')
            : agent.description.isEmpty
            ? null
            : agent.description,
        selected: device == null ? null : agent.id == current,
        trailingAction: !busy && action != null,
        trailing: busy
            ? const SizedBox.square(
                dimension: 20,
                child: CircularProgressIndicator(strokeWidth: 2.4),
              )
            : action,
        onTap: device == null
            ? () => unawaited(_open(AgentLocations.detail(agent.id)))
            : owner && agent.id != current
            ? () => unawaited(_choose(device.id, agent))
            : null,
      );
    }

    Widget footer(Paged<Agent> list, AgentScope scope) => LoadMoreFooter(
      loading: list.loadingMore,
      hasMore: list.hasMore,
      onLoadMore: () =>
          unawaited(ref.read(agentListProvider(scope).notifier).loadMore()),
    );

    final hasCurrent = current != null;
    return AppRefresh(
      onRefresh: _refresh,
      child: ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        padding: const EdgeInsets.only(bottom: AppSpacing.xxl),
        children: [
          Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: AppSpacing.note,
              vertical: AppSpacing.xs,
            ),
            child: Text(
              owner ? strings.endsConversation : strings.ownerOnly,
              style: context.text.small,
            ),
          ),
          SectionHeader(
            strings.templates,
            actionLabel: hasCurrent ? strings.currentDetail : null,
            onAction: hasCurrent
                ? () => unawaited(
                    _open(AgentLocations.detail(current, deviceId: device!.id)),
                  )
                : null,
          ),
          if (templates.items.isEmpty)
            MessageView(icon: AppIcons.user, message: strings.noTemplates)
          else
            GroupCard(
              children: [
                for (final (index, agent) in templates.items.indexed)
                  row(
                    agent,
                    index,
                    custom
                        ? TextLink(
                            label: strings.copy,
                            onPressed: () => unawaited(
                              _open(AgentLocations.createFrom(agent.id)),
                            ),
                          )
                        : null,
                  ),
              ],
            ),
          footer(templates, _templates),
          // Without the feature, the section is only there for characters made
          // before.
          if (custom || mine.items.isNotEmpty) SectionHeader(strings.mine),
          if (mine.items.isEmpty && custom)
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: AppSpacing.note),
              child: Text(strings.noMine, style: context.text.body),
            )
          else if (mine.items.isNotEmpty)
            GroupCard(
              children: [
                for (final (index, agent) in mine.items.indexed)
                  row(
                    agent,
                    templates.items.length + index,
                    custom
                        ? RoundIconButton(
                            key: ValueKey('agent.edit.${agent.id}'),
                            icon: AppIcons.gear,
                            label: '${strings.edit} ${agent.name}',
                            size: 32,
                            onPressed: () =>
                                unawaited(_open(ToyPaths.editAgent(agent.id))),
                          )
                        : TextLink(
                            label: CoreStrings.of(context).delete,
                            onPressed: () => unawaited(_delete(agent)),
                          ),
                  ),
              ],
            ),
          footer(mine, _mine),
          if (custom)
            Padding(
              padding: const EdgeInsets.fromLTRB(
                AppSpacing.page,
                AppSpacing.l,
                AppSpacing.page,
                0,
              ),
              child: AppButton(
                key: const Key('agents.create'),
                label: strings.create,
                onPressed: () => unawaited(_open(ToyPaths.createAgent)),
              ),
            ),
        ],
      ),
    );
  }
}
