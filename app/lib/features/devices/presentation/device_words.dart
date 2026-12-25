import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/modules/device_strings.dart';
import '../../../core/modules/module_registry.dart';

/// The words of the product of [device]; neutral ones while it is not known or
/// when its module fails to say.
DeviceStrings deviceStrings(
  BuildContext context,
  WidgetRef ref,
  DeviceDetail? device,
) {
  final locale = Localizations.localeOf(context);
  final generic = DeviceStrings.generic(
    locale,
    device != null
        ? DeviceWords.of(device.display)
        : locale.languageCode == 'zh'
        ? const DeviceWords(thing: '设备', unbind: '移除设备')
        : const DeviceWords(thing: 'Device', unbind: 'Remove the device'),
  );
  if (device == null) return generic;
  try {
    return ref
        .watch(moduleRegistryProvider)
        .of(device.display.module)
        .strings(locale, device.display);
  } catch (error, stack) {
    FlutterError.reportError(
      FlutterErrorDetails(exception: error, stack: stack),
    );
    return generic;
  }
}
