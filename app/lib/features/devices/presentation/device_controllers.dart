// What the pages about one device load. All of it is dropped when they close.

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/api/api.dart';
import '../../../core/paging/paged_notifier.dart';
import '../data/devices_repository_provider.dart';

/// A device and its property definitions.
class DeviceController extends AsyncNotifier<DeviceDetail> {
  DeviceController(this.id);

  final String id;

  @override
  Future<DeviceDetail> build() => ref.watch(devicesRepositoryProvider).get(id);

  /// Reloads, keeping what is shown and throwing when that fails. A device that is
  /// gone replaces what is shown.
  Future<void> refresh() async {
    try {
      final detail = await ref.read(devicesRepositoryProvider).get(id);
      if (ref.mounted) state = AsyncData(detail);
    } on ApiException catch (error, stackTrace) {
      if (ref.mounted && error.matches(ErrorCode.deviceNotFound)) {
        state = AsyncError(error, stackTrace);
      }
      rethrow;
    }
  }

  Future<void> rename(String name) async {
    final detail = await ref
        .read(devicesRepositoryProvider)
        .update(id, name: name);
    if (ref.mounted) state = AsyncData(detail);
  }
}

final deviceProvider = AsyncNotifierProvider.autoDispose
    .family<DeviceController, DeviceDetail, String>(DeviceController.new);

/// The property values of a device.
class ShadowController extends AsyncNotifier<DeviceShadow> {
  ShadowController(this.id);

  final String id;

  @override
  Future<DeviceShadow> build() =>
      ref.watch(devicesRepositoryProvider).shadow(id);

  /// An answer older than what is shown is dropped.
  void _accept(DeviceShadow shadow) {
    final shown = state.value;
    if (ref.mounted && (shown == null || shadow.version >= shown.version)) {
      state = AsyncData(shadow);
    }
  }

  Future<void> refresh() async =>
      _accept(await ref.read(devicesRepositoryProvider).shadow(id));

  Future<void> set(String property, Object value) async => _accept(
    await ref.read(devicesRepositoryProvider).setProperties(id, {
      property: value,
    }),
  );
}

final shadowProvider = AsyncNotifierProvider.autoDispose
    .family<ShadowController, DeviceShadow, String>(ShadowController.new);

/// The firmware of a device.
class FirmwareController extends AsyncNotifier<DeviceFirmware> {
  FirmwareController(this.id);

  final String id;

  @override
  Future<DeviceFirmware> build() =>
      ref.watch(devicesRepositoryProvider).firmware(id);

  /// Reloads, keeping what is shown and throwing when that fails.
  Future<void> refresh() async {
    final firmware = await ref.read(devicesRepositoryProvider).firmware(id);
    if (ref.mounted) state = AsyncData(firmware);
  }

  Future<void> upgrade() async {
    final firmware = await ref
        .read(devicesRepositoryProvider)
        .upgradeFirmware(id);
    if (ref.mounted) state = AsyncData(firmware);
  }
}

final firmwareProvider = AsyncNotifierProvider.autoDispose
    .family<FirmwareController, DeviceFirmware, String>(FirmwareController.new);

final servicesProvider = FutureProvider.autoDispose
    .family<List<ThingService>, String>(
      (ref, id) => ref.watch(devicesRepositoryProvider).services(id),
    );

/// The devices behind a gateway.
class ChildrenController extends PagedNotifier<Device> {
  ChildrenController(this.id);

  final String id;

  @override
  Future<Paged<Device>> build() {
    ref.watch(devicesRepositoryProvider);
    return super.build();
  }

  @override
  Future<PageResult<Device>> fetch(String? cursor) =>
      ref.read(devicesRepositoryProvider).children(id, cursor: cursor);
}

final childrenProvider = AsyncNotifierProvider.autoDispose
    .family<ChildrenController, Paged<Device>, String>(ChildrenController.new);
