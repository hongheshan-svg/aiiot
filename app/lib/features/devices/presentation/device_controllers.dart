// What the pages about one toy load. All of it is dropped when they close.

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/api/api.dart';
import '../../../core/brand/brand_config.dart';
import '../../../core/brand/brand_controller.dart';
import '../../agents/data/agents_repository_provider.dart';
import '../data/devices_repository_provider.dart';

/// A toy and its property definitions.
class DeviceController extends AsyncNotifier<DeviceDetail> {
  DeviceController(this.id);

  final String id;

  @override
  Future<DeviceDetail> build() => ref.watch(devicesRepositoryProvider).get(id);

  /// Reloads, keeping what is shown and throwing when that fails. A toy that is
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

/// The property values of a toy.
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

/// The firmware of a toy.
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

/// The name of the voice of an agent, or null when it is not among the voices
/// that can be used. The device only carries the agent's name.
final agentVoiceProvider = FutureProvider.autoDispose.family<String?, String>((
  ref,
  agentId,
) async {
  final agents = ref.watch(agentsRepositoryProvider);
  final cloning = ref.watch(
    brandProvider.select((brand) => brand.has(BrandFeature.voiceClone)),
  );
  final voiceId = (await agents.get(agentId)).voiceId;
  if (voiceId == null) return null;
  String? cursor;
  do {
    final page = await agents.voices(cursor: cursor);
    for (final voice in page.items) {
      if (voice.id == voiceId) {
        // The toy speaks with the default voice while cloning is off.
        return cloning || voice.kind != VoiceKind.cloned ? voice.name : null;
      }
    }
    cursor = page.nextCursor.isEmpty ? null : page.nextCursor;
  } while (cursor != null);
  return null;
});
