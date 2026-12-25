import 'package:go_router/go_router.dart';

import '../../core/routing/feature_routes.dart';
import 'presentation/bind_device_page.dart';
import 'presentation/device_detail_page.dart';
import 'presentation/device_firmware_page.dart';
import 'presentation/device_info_page.dart';
import 'presentation/device_services_page.dart';
import 'presentation/voice_lock_page.dart';

class DevicesRoutes extends FeatureRoutes {
  const DevicesRoutes({required this.others});

  /// Features whose [underDevice] pages open from the device page.
  final List<FeatureRoutes> others;

  @override
  List<RouteBase> get devicesTab => [
    fullPage(
      'bind',
      (state) => BindDevicePage(
        startAtGuide: state.uri.queryParameters['step'] == 'guide',
      ),
    ),
    fullPage(
      ':deviceId',
      (state) => DeviceDetailPage(state.pathParameters['deviceId']!),
      routes: [
        fullPage(
          'info',
          (state) => DeviceInfoPage(state.pathParameters['deviceId']!),
        ),
        fullPage(
          'services',
          (state) => DeviceServicesPage(state.pathParameters['deviceId']!),
        ),
        fullPage(
          'firmware',
          (state) => DeviceFirmwarePage(state.pathParameters['deviceId']!),
        ),
        fullPage(
          'voice-lock',
          (state) => VoiceLockPage(state.pathParameters['deviceId']!),
        ),
        for (final feature in others) ...feature.underDevice,
      ],
    ),
  ];
}
