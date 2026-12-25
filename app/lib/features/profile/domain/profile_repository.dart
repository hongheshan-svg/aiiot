import '../../../core/api/api.dart';

/// The user's own account. Every method throws [ApiException].
///
/// After [get] or [update], pass the result to `SessionStore.updateUser`; after
/// [deleteAccount], call `SessionStore.end`.
abstract interface class ProfileRepository {
  Future<User> get();

  /// Changes only the given fields. An empty [avatarUrl] removes the avatar;
  /// a new one comes from `core/uploads/image_uploader.dart`.
  Future<User> update({String? nickname, String? avatarUrl});

  /// Irreversible.
  Future<void> deleteAccount();
}
