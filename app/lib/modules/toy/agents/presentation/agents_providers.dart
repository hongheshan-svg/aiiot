import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../../core/api/api.dart';
import '../../../../core/paging/paged_notifier.dart';
import '../../../../features/devices/data/devices_repository_provider.dart';
import '../data/agents_repository_provider.dart';

/// One of the two lists of characters: built-in ones, or the user's own.
class AgentListController extends PagedNotifier<Agent> {
  AgentListController(this.scope);

  final AgentScope scope;

  @override
  Future<Paged<Agent>> build() {
    ref.watch(agentsRepositoryProvider);
    return super.build();
  }

  @override
  Future<PageResult<Agent>> fetch(String? cursor) =>
      ref.read(agentsRepositoryProvider).list(scope: scope, cursor: cursor);
}

final agentListProvider = AsyncNotifierProvider.autoDispose
    .family<AgentListController, Paged<Agent>, AgentScope>(
      AgentListController.new,
    );

final agentProvider = FutureProvider.autoDispose.family<Agent, String>(
  (ref, id) => ref.watch(agentsRepositoryProvider).get(id),
);

/// The toy a character is being chosen for.
final agentDeviceProvider = FutureProvider.autoDispose
    .family<DeviceDetail, String>(
      (ref, id) => ref.watch(devicesRepositoryProvider).get(id),
    );

/// Every voice, of one language or (null) of all. There are few, so all pages
/// are read at once.
final voicesProvider = FutureProvider.autoDispose.family<List<Voice>, String?>((
  ref,
  language,
) async {
  final repository = ref.watch(agentsRepositoryProvider);
  final voices = <Voice>[];
  String? cursor;
  do {
    final page = await repository.voices(language: language, cursor: cursor);
    voices.addAll(page.items);
    cursor = page.nextCursor.isEmpty ? null : page.nextCursor;
  } while (cursor != null);
  return voices;
});
