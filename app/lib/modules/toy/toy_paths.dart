import '../../core/routing/app_paths.dart';

/// Locations of the pages the toy module adds.
abstract final class ToyPaths {
  static String voiceLock(String id) => '${AppPaths.device(id)}/voice-lock';
  static String sessions(String id) => '${AppPaths.device(id)}/sessions';
  static String sessionMessages(String deviceId, String sessionId) =>
      '${sessions(deviceId)}/$sessionId';

  static String wake(String id) => '${AppPaths.device(id)}/wake-word';

  /// Push this one. [kind] is `check` or `recording`.
  static String wakeConsent(String id, String kind) =>
      '${wake(id)}/consent/$kind';

  static const agents = '/agents';
  static const provisioning = '/provisioning';

  /// Choosing the character of one toy. Push this one, so that back returns to
  /// the toy, and reload the toy afterwards.
  static String agentsForDevice(String deviceId) => '$agents?device=$deviceId';
  static const createAgent = '/agents/new';

  /// Push this one: it pops with the chosen voice's id.
  static const pickVoice = '/agents/voices';
  static String agent(String id) => '/agents/$id';
  static String editAgent(String id) => '/agents/$id/edit';

  // Reached from several tabs, so these are pushed and back returns.
  static const voices = '/voices';
  static const recordVoice = '/voices/record';
  static const members = '/members';
  static String member(String id) => '/members/$id';
  static String enrolMember(String id) => '/members/$id/enrol';
}
