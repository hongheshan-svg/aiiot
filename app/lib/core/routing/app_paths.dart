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
  static String deviceServices(String id) => '/devices/$id/services';
  static String deviceFirmware(String id) => '/devices/$id/firmware';
  static String deviceVoiceLock(String id) => '/devices/$id/voice-lock';
  static String deviceSessions(String id) => '/devices/$id/sessions';
  static String sessionMessages(String deviceId, String sessionId) =>
      '/devices/$deviceId/sessions/$sessionId';

  static const agents = '/agents';

  /// Choosing the character of one toy. Push this one, so that back returns to
  /// the toy, and reload the toy afterwards.
  static String agentsForDevice(String deviceId) => '$agents?device=$deviceId';
  static const createAgent = '/agents/new';

  /// Push this one: it pops with the chosen voice's id.
  static const pickVoice = '/agents/voices';
  static String agent(String id) => '/agents/$id';
  static String editAgent(String id) => '/agents/$id/edit';

  static const profile = '/profile';
  static const editProfile = '/profile/edit';
  static const settings = '/profile/settings';
  static const legal = '/profile/legal';
  static const deleteAccount = '/profile/settings/delete-account';

  // Reached from several tabs, so these are pushed and back returns.
  static const voices = '/voices';
  static const recordVoice = '/voices/record';
  static const members = '/members';
  static String member(String id) => '/members/$id';
  static String enrolMember(String id) => '/members/$id/enrol';

  static const provisioning = '/provisioning';
}
