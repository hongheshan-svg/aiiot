import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../api/generated/app_api.dart' show TokenPair, User;
import '../storage/key_value_store.dart';

@immutable
class Session {
  const Session({
    required this.accessToken,
    required this.refreshToken,
    required this.user,
  });

  Session.fromTokens(TokenPair pair)
    : this(
        accessToken: pair.accessToken,
        refreshToken: pair.refreshToken,
        user: pair.user,
      );

  final String accessToken;
  final String refreshToken;
  final User user;
}

enum SessionEnd { signedOut, expired }

/// The one place that knows who is signed in.
///
/// Kept in memory for synchronous reads and mirrored to secure storage. Notifies
/// listeners on every change; the router redirects on it.
class SessionStore extends ChangeNotifier {
  SessionStore(this._storage);

  static const _key = 'aiiot.session';

  final KeyValueStore _storage;
  Session? _current;
  SessionEnd? _lastEnd;
  Future<void> _pending = Future.value();

  Session? get current => _current;

  /// Why the previous session ended, or null if there was none since launch.
  SessionEnd? get lastEnd => _lastEnd;

  /// Restores the session saved by an earlier launch.
  Future<void> restore() async {
    try {
      final raw = await _storage.read(_key);
      if (raw == null) return;
      final json = jsonDecode(raw) as Map<String, dynamic>;
      _current = Session(
        accessToken: json['access_token'] as String,
        refreshToken: json['refresh_token'] as String,
        user: User.fromJson(json['user'] as Map<String, dynamic>),
      );
      notifyListeners();
    } catch (error) {
      // Unreadable storage (restored backup, older format): sign in again.
      debugPrint('Discarding the stored session: ${error.runtimeType}');
      await _persist(() => _storage.delete(_key));
    }
  }

  Future<void> save(Session session) {
    _current = session;
    _lastEnd = null;
    notifyListeners();
    final raw = jsonEncode({
      'access_token': session.accessToken,
      'refresh_token': session.refreshToken,
      'user': session.user.toJson(),
    });
    return _persist(() => _storage.write(_key, raw));
  }

  /// Call after the profile changed.
  Future<void> updateUser(User user) async {
    final session = _current;
    if (session == null) return;
    await save(
      Session(
        accessToken: session.accessToken,
        refreshToken: session.refreshToken,
        user: user,
      ),
    );
  }

  Future<void> end(SessionEnd reason) {
    _current = null;
    _lastEnd = reason;
    notifyListeners();
    return _persist(() => _storage.delete(_key));
  }

  /// Writes in call order. A failing write only costs the next restore.
  Future<void> _persist(Future<void> Function() write) =>
      _pending = _pending.then((_) => write()).catchError((Object error) {
        debugPrint('Session storage failed: ${error.runtimeType}');
      });
}

final sessionStoreProvider = Provider<SessionStore>((ref) {
  final store = SessionStore(ref.watch(secureStoreProvider));
  ref.onDispose(store.dispose);
  return store;
});

class _CurrentUser extends Notifier<User?> {
  @override
  User? build() {
    final store = ref.watch(sessionStoreProvider);
    void update() => state = store.current?.user;
    store.addListener(update);
    ref.onDispose(() => store.removeListener(update));
    return store.current?.user;
  }
}

/// The signed-in user, or null.
final currentUserProvider = NotifierProvider<_CurrentUser, User?>(
  _CurrentUser.new,
);

/// Repositories watch this so that everything loaded for one user is dropped
/// when another signs in.
final currentUserIdProvider = Provider<String?>(
  (ref) => ref.watch(currentUserProvider.select((user) => user?.id)),
);
