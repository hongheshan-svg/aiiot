import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/api/api.dart';
import '../../../core/paging/paged_notifier.dart';
import '../data/devices_repository_provider.dart';

/// The device list. Other pages of this feature call [refresh] after changing
/// a device.
class DevicesController extends PagedNotifier<Device> {
  @override
  Future<Paged<Device>> build() {
    ref.watch(devicesRepositoryProvider);
    return super.build();
  }

  @override
  Future<PageResult<Device>> fetch(String? cursor) =>
      ref.read(devicesRepositoryProvider).list(cursor: cursor);

  /// Binds a device and shows it in the list without waiting for a reload.
  Future<Device> bind({required String activationCode, String? name}) async {
    final device = await ref
        .read(devicesRepositoryProvider)
        .bind(activationCode: activationCode, name: name);
    if (!ref.mounted) return device;
    final current = state.value;
    if (current == null) {
      ref.invalidateSelf();
    } else {
      state = AsyncData(
        Paged(
          // Sending a code again answers the toy already added.
          items: [device, ...current.items.where((d) => d.id != device.id)],
          nextCursor: current.nextCursor,
        ),
      );
    }
    return device;
  }
}

final devicesControllerProvider =
    AsyncNotifierProvider.autoDispose<DevicesController, Paged<Device>>(
      DevicesController.new,
    );
