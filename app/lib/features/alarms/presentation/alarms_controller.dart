import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/api/api.dart';
import '../../../core/paging/paged_notifier.dart';
import '../data/alarms_repository_provider.dart';

/// Which alarms: of one device or of all, going on or past.
typedef AlarmFilter = ({String? device, bool active});

class AlarmsController extends PagedNotifier<Alarm> {
  AlarmsController(this.filter);

  final AlarmFilter filter;

  @override
  Future<Paged<Alarm>> build() {
    ref.watch(alarmsRepositoryProvider);
    return super.build();
  }

  @override
  Future<PageResult<Alarm>> fetch(String? cursor) => ref
      .read(alarmsRepositoryProvider)
      .list(active: filter.active, deviceId: filter.device, cursor: cursor);

  Future<void> acknowledge(String id) async {
    final changed = await ref.read(alarmsRepositoryProvider).acknowledge(id);
    final current = state.value;
    if (!ref.mounted || current == null) return;
    state = AsyncData(
      Paged(
        items: [
          for (final alarm in current.items) alarm.id == id ? changed : alarm,
        ],
        nextCursor: current.nextCursor,
      ),
    );
  }
}

final alarmsProvider = AsyncNotifierProvider.autoDispose
    .family<AlarmsController, Paged<Alarm>, AlarmFilter>(AlarmsController.new);
