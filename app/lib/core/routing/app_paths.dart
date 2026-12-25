/// Every location in the app.
///
/// Features navigate to each other through these, so that no feature imports
/// another one's pages. Within a tab use `context.go`; to open a page on top of
/// an unrelated one, or to get a result back, use `context.push`.
abstract final class AppPaths {
  static const consent = '/consent';
  static const login = '/login';
  static const register = '/register';

  static const devices = '/devices';
  static const bindDevice = '/devices/bind';
  static String device(String id) => '/devices/$id';
  static const alarms = '/devices/alarms';
  static String deviceServices(String id) => '/devices/$id/services';
  static String deviceFirmware(String id) => '/devices/$id/firmware';
  static String deviceAlarms(String id) => '/devices/$id/alarms';
  static String deviceTrends(String id, [String? property]) => Uri(
    path: '/devices/$id/trends',
    queryParameters: property == null ? null : {'property': property},
  ).toString();

  static const profile = '/profile';
  static const editProfile = '/profile/edit';
  static const settings = '/profile/settings';
  static const legal = '/profile/legal';
  static const deleteAccount = '/profile/settings/delete-account';
}
