import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../core/modules/module_registry.dart';
import '../core/push/push_gateway.dart';
import '../core/routing/app_paths.dart';
import '../core/storage/key_value_store.dart';
import '../features/devices/presentation/devices_controller.dart';
import '../features/push/data/push_providers.dart';
import '../features/push/presentation/ask_permission.dart';

/// Offers pushes on the home page, the first time it has a device that can
/// raise alarms. Once per installation.
class PushOffer extends ConsumerStatefulWidget {
  const PushOffer({required this.child, super.key});

  static const offeredKey = 'aiiot.push.offered';

  final Widget child;

  @override
  ConsumerState<PushOffer> createState() => _PushOfferState();
}

class _PushOfferState extends ConsumerState<PushOffer> {
  bool _offering = false;

  bool get _onHome =>
      mounted &&
      (ModalRoute.isCurrentOf(context) ?? false) &&
      GoRouter.of(context).state.matchedLocation == AppPaths.devices;

  Future<void> _offer() async {
    if (_offering || !_onHome) return;
    if (!ref.read(pushGatewayProvider).available) return;
    _offering = true;
    try {
      final store = ref.read(plainStoreProvider);
      if (await store.read(PushOffer.offeredKey) != null) return;
      final permission = await ref.read(pushPermissionProvider.future);
      if (permission != PushPermission.notAsked || !_onHome || !mounted) return;
      await store.write(PushOffer.offeredKey, 'yes');
      if (mounted) await askForPushes(context, ref);
    } finally {
      _offering = false;
    }
  }

  @override
  Widget build(BuildContext context) {
    // Rebuilt when the page is uncovered or its tab shown again.
    ModalRoute.isCurrentOf(context);
    TickerMode.valuesOf(context);
    final registry = ref.watch(moduleRegistryProvider);
    final alarmable =
        ref
            .watch(devicesControllerProvider)
            .value
            ?.items
            .any((d) => registry.of(d.display.module).raisesAlarms) ??
        false;
    if (alarmable) {
      WidgetsBinding.instance.addPostFrameCallback((_) => unawaited(_offer()));
    }
    return widget.child;
  }
}
