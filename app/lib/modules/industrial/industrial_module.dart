import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/api/api.dart';
import '../../core/modules/product_module.dart';
import '../../core/theme/tokens.dart';
import '../../core/widgets/app_icons.dart';
import '../../features/alarms/presentation/alarms_controller.dart';
import '../generic/generic_module.dart';
import 'industrial_body.dart';

/// Gateways and the meters behind them: the alarms going on at the top, then the
/// readings with their time and quality.
class IndustrialModule extends GenericModule {
  const IndustrialModule();

  @override
  Set<String> get names => const {'industrial_gateway', 'modbus_meter'};

  @override
  AppIcons get icon => AppIcons.gauge;

  @override
  IconTone get tone => IconTone.green;

  @override
  AppHalo halo({required bool awake}) => awake ? AppHalo.home : AppHalo.off;

  @override
  Widget deviceBody(BuildContext context, DevicePageData page) =>
      IndustrialBody(page: page);

  @override
  Future<void> refreshDevice(WidgetRef ref, String deviceId) async {
    await super.refreshDevice(ref, deviceId);
    ref.invalidate(alarmsProvider((device: deviceId, active: true)));
  }
}
