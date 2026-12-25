import '../../../../core/api/api.dart';
import '../../../../core/recorder/recording.dart';

/// The user's cloned voices. Every method throws [ApiException].
abstract interface class VoicesRepository {
  /// Newest first, in every status.
  Future<PageResult<Voice>> mine({String? cursor});

  Future<Voice> get(String id);

  /// Answers with the voice in `training`. [consent] was given on screen.
  Future<Voice> clone({
    required Recording recording,
    required String name,
    required String language,
    required bool consent,
  });

  Future<void> delete(String id);
}
