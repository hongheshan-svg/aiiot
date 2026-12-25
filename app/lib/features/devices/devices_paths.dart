import '../../core/routing/app_paths.dart';

/// Locations only this feature goes to.
abstract final class DevicesPaths {
  static String info(String deviceId) => '${AppPaths.device(deviceId)}/info';
}
