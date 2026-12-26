import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:uuid/uuid.dart';

import '../../../core/api/api.dart';
import '../../../core/brand/brand_controller.dart';
import '../../../core/consent/consent_store.dart';
import '../../../core/preferences/app_preferences.dart';
import '../../../core/push/push_gateway.dart';
import '../../../core/push/time_zones.dart';
import '../../../core/session/session_store.dart';
import '../../../core/storage/key_value_store.dart';
import 'push_providers.dart';

/// Keeps the server told where this user's pushes go.
class PushRegistrar {
  PushRegistrar(this._ref, {this.leaveTimeout = const Duration(seconds: 3)});

  static const _installationKey = 'aiiot.push.installation';
  static const _ownerKey = 'aiiot.push.owner';

  final Ref _ref;

  /// How long signing out waits for the server.
  final Duration leaveTimeout;

  Future<void> _queue = Future.value();

  /// What the server was last told, this launch.
  (String, String, String, String, String)? _sent;

  /// The user signing out: nothing more is registered for them.
  String? _leaving;
  Future<String>? _installation;

  /// A random id, made at the first use and kept in the app's storage.
  Future<String> installationId() => _installation ??= () async {
    final store = _ref.read(plainStoreProvider);
    final kept = await store.read(_installationKey);
    if (kept != null) return kept;
    final made = const Uuid().v4();
    await store.write(_installationKey, made);
    return made;
  }();

  /// The account this phone was last registered for; a tapped push is for it.
  Future<String?> owner() => _ref.read(plainStoreProvider).read(_ownerKey);

  /// Registers when something changed. Called at every start, sign-in, change
  /// of token or language, and return to the app.
  Future<void> sync() => _queue = _queue.then((_) => _sync());

  Future<void> _sync() async {
    try {
      final user = _ref.read(sessionStoreProvider).current?.user.id;
      if (user == null) {
        _sent = null;
        _leaving = null;
        return;
      }
      final gateway = _ref.read(pushGatewayProvider);
      final token = gateway.token;
      final consented = _ref
          .read(consentStoreProvider)
          .covers(termsVersionOf(_ref.read(brandProvider)));
      if (token == null || !consented || _leaving == user) return;
      // Its `toString` holds the token: it is never printed.
      final phone = PushPhoneRegistration$Request(
        platform: PushPhoneRegistrationPlatform.fromJson(gateway.platform),
        channel: PushPhoneRegistrationChannel.fromJson(gateway.channel),
        token: token,
        locale: _ref.read(effectiveLocaleProvider).toLanguageTag(),
        timezone: await _ref.read(timeZonesProvider).current(),
      );
      final key = (user, gateway.channel, token, phone.locale, phone.timezone);
      if (key == _sent) return;
      final id = await installationId();
      await _ref.read(pushRepositoryProvider).register(id, phone);
      _sent = key;
      await _ref.read(plainStoreProvider).write(_ownerKey, user);
    } on ApiException catch (error) {
      // Tried again at the next change or return.
      debugPrint('Could not register for pushes: ${error.code}');
    } catch (error) {
      // The type only: a message could carry the token.
      debugPrint('Could not register for pushes: ${error.runtimeType}');
    }
  }

  /// Before signing out, while the session still works. Never throws and never
  /// takes longer than [leaveTimeout]; the server also forgets the phone when
  /// the session ends.
  Future<void> leave() async {
    final user = _ref.read(sessionStoreProvider).current?.user.id;
    _leaving = user;
    _sent = null;
    if (!_ref.read(pushGatewayProvider).available) return;
    try {
      await _queue
          .then((_) async {
            final id = await installationId();
            // Too late: the request would be made as whoever is in now.
            if (_ref.read(sessionStoreProvider).current?.user.id != user) {
              return;
            }
            await _ref.read(pushRepositoryProvider).unregister(id);
          })
          .timeout(leaveTimeout);
    } catch (error) {
      debugPrint('Could not remove this phone: ${error.runtimeType}');
    }
  }
}

final pushRegistrarProvider = Provider<PushRegistrar>(PushRegistrar.new);
