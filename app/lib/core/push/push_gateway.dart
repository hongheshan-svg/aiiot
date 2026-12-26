/// Where the app meets the platform's push service. The real ones (APNs, FCM,
/// an aggregator) implement [PushGateway] and are chosen in `lib/app/push.dart`;
/// `docs/app-design.md` says what each needs.
library;

import 'dart:async';
import 'dart:math';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

enum PushPermission { notAsked, granted, denied }

/// What came with a push: string values keyed as the server sends them.
/// Untrusted; read it with `PushTarget.parse`.
typedef PushData = Map<String, Object?>;

abstract interface class PushGateway {
  /// False when this build has no push service: nothing is asked, registered
  /// or received, and the other members answer emptily.
  bool get available;

  /// `ios` or `android`.
  String get platform;

  /// `apns`, `fcm` or `jpush`.
  String get channel;

  Future<PushPermission> permission();

  /// Shows the system's question, if it can still be asked.
  Future<PushPermission> requestPermission();

  /// This installation's token, or null while there is none. Never logged.
  String? get token;

  /// Each new or changed token.
  Stream<String> get tokenChanges;

  /// The push whose tap started the app, answered once.
  Future<PushData?> takeLaunchPush();

  /// Taps on pushes while the app runs or is in the background.
  Stream<PushData> get opened;

  /// Pushes arriving while the app is in front.
  Stream<PushData> get received;

  /// The system's notification settings of this app.
  Future<void> openSystemSettings();
}

/// A build that talks to a real server and has no push service built in.
class UnavailablePushGateway implements PushGateway {
  const UnavailablePushGateway();

  @override
  bool get available => false;

  @override
  String get platform => '';

  @override
  String get channel => '';

  @override
  Future<PushPermission> permission() async => PushPermission.notAsked;

  @override
  Future<PushPermission> requestPermission() async => PushPermission.notAsked;

  @override
  String? get token => null;

  @override
  Stream<String> get tokenChanges => const Stream.empty();

  @override
  Future<PushData?> takeLaunchPush() async => null;

  @override
  Stream<PushData> get opened => const Stream.empty();

  @override
  Stream<PushData> get received => const Stream.empty();

  @override
  Future<void> openSystemSettings() async {}
}

/// For the fake backend, tests and the automatic flows. Nothing is delivered
/// by a push service; tests deliver with [deliver] and [tap].
class FakePushGateway implements PushGateway {
  FakePushGateway({
    PushPermission permission = PushPermission.notAsked,
    this.answer = PushPermission.granted,
    this.launch,
    String? token,
  }) : _permission = permission,
       _token = token ?? _randomToken() {
    if (permission == PushPermission.granted) _issued = _token;
  }

  static String _randomToken() {
    final random = Random.secure();
    return 'fake-${List.generate(16, (_) => random.nextInt(16).toRadixString(16)).join()}';
  }

  /// What the user says when asked.
  PushPermission answer;
  PushData? launch;
  int asked = 0;
  int settingsOpened = 0;

  PushPermission _permission;
  String _token;
  String? _issued;

  final _tokens = StreamController<String>.broadcast();
  final _opened = StreamController<PushData>.broadcast();
  final _received = StreamController<PushData>.broadcast();

  @override
  bool get available => true;

  @override
  String get platform =>
      defaultTargetPlatform == TargetPlatform.iOS ? 'ios' : 'android';

  @override
  String get channel => platform == 'ios' ? 'apns' : 'fcm';

  @override
  Future<PushPermission> permission() async => _permission;

  @override
  Future<PushPermission> requestPermission() async {
    if (_permission == PushPermission.notAsked) {
      asked++;
      _permission = answer;
      if (answer == PushPermission.granted) rotate(_token);
    }
    return _permission;
  }

  /// As if the user changed it in the system settings.
  void setPermission(PushPermission permission) {
    _permission = permission;
    if (permission == PushPermission.granted) rotate(_token);
  }

  @override
  String? get token => _issued;

  void rotate(String token) {
    _token = token;
    _issued = token;
    _tokens.add(token);
  }

  @override
  Stream<String> get tokenChanges => _tokens.stream;

  @override
  Future<PushData?> takeLaunchPush() async {
    final data = launch;
    launch = null;
    return data;
  }

  @override
  Stream<PushData> get opened => _opened.stream;

  @override
  Stream<PushData> get received => _received.stream;

  void tap(PushData data) => _opened.add(data);

  void deliver(PushData data) => _received.add(data);

  @override
  Future<void> openSystemSettings() async => settingsOpened++;
}

/// Set by the composition root, `lib/app/push.dart`.
final pushGatewayProvider = Provider<PushGateway>(
  (ref) => throw StateError('pushGatewayProvider is not overridden'),
);
