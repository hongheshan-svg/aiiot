import 'dart:convert';

import '../api/generated/app_api.dart';
import '../api/page_result.dart';
import '../errors/api_exception.dart';
import 'fake_seed.dart';

/// One toy and everything the server knows about it.
class FakeDevice {
  FakeDevice({
    required this.detail,
    required this.shadow,
    required this.services,
    required this.firmware,
  });

  DeviceDetail detail;
  DeviceShadow shadow;
  List<ThingService> services;
  DeviceFirmware firmware;

  /// The list form of [detail].
  Device get summary => Device(
    id: detail.id,
    name: detail.name,
    status: detail.status,
    online: detail.online,
    lastSeenAt: detail.lastSeenAt,
    bindingRole: detail.bindingRole,
    product: detail.product,
    agent: detail.agent,
    voiceLock: detail.voiceLock,
    deviceKey: detail.deviceKey,
    serialNumber: detail.serialNumber,
    firmwareVersion: detail.firmwareVersion,
    boardType: detail.boardType,
    activatedAt: detail.activatedAt,
    createdAt: detail.createdAt,
  );
}

/// One user and what belongs to them. Lists are in the order the API returns.
class FakeAccount {
  FakeAccount({
    required this.user,
    this.password,
    List<FakeDevice>? devices,
    List<Agent>? agents,
    List<ChatSession>? sessions,
    Map<String, List<ChatMessage>>? messages,
  }) : devices = devices ?? [],
       agents = agents ?? [],
       sessions = sessions ?? [],
       messages = messages ?? {};

  User user;
  final String? password;
  final List<FakeDevice> devices;

  /// The user's own agents; templates are in [FakeBackend.templates].
  final List<Agent> agents;
  final List<ChatSession> sessions;

  /// By session id.
  final Map<String, List<ChatMessage>> messages;

  FakeDevice device(String id) => devices.firstWhere(
    (device) => device.detail.id == id,
    orElse: () => throw ApiException.known(ErrorCode.deviceNotFound, 404),
  );
}

/// An in-memory platform holding the state all fake repositories share.
///
/// It is deterministic: no randomness, and time comes from [now]. State lives
/// until the app restarts; sessions survive a restart because tokens carry the
/// user they were issued to.
class FakeBackend {
  FakeBackend({DateTime Function()? now}) : now = now ?? DateTime.now {
    final seed = FakeSeed(this.now().toUtc());
    templates.addAll(seed.templates);
    voices.addAll(seed.voices);
    waitingDevices.addAll(seed.waitingDevices);
    for (final account in seed.accounts) {
      accounts[account.user.id] = account;
    }
  }

  static const smsCode = '123456';
  static const demoPhone = '+8613800138000';
  static const demoEmail = 'demo@example.com';
  static const demoPassword = 'demo1234';

  /// Entering this code reports that it has expired.
  static const expiredActivationCode = '000000';

  /// Entering this code reports that the device has an owner.
  static const boundActivationCode = '111111';

  static const accessTokenLifetime = Duration(minutes: 15);
  static const refreshTokenLifetime = Duration(days: 30);

  final DateTime Function() now;
  final Map<String, FakeAccount> accounts = {};
  final List<Agent> templates = [];
  final List<Voice> voices = [];

  /// Devices announcing an activation code, by code.
  final Map<String, FakeDevice> waitingDevices = {};

  /// Whether the brand lets users create and change characters. Tests turn it
  /// off to get the server's refusal.
  bool customAgents = true;

  /// How many times a refresh token was exchanged. For tests.
  int refreshCount = 0;

  final Set<String> _usedRefreshTokens = {};
  final Set<String> _deletedUsers = {};
  int _sequence = 0;

  // Tokens carry a sequence number; those below these marks have expired.
  int _accessValidFrom = 0;
  int _refreshValidFrom = 0;

  /// A new id in the shape of a UUIDv7.
  String newId() {
    final millis = now().millisecondsSinceEpoch
        .toRadixString(16)
        .padLeft(12, '0');
    final suffix = (++_sequence).toRadixString(16).padLeft(12, '0');
    return '${millis.substring(0, 8)}-${millis.substring(8)}-7000-8000-$suffix';
  }

  /// Cuts a full list into pages the way the server does.
  PageResult<T> page<T>(List<T> all, {String? cursor, int limit = 20}) {
    final start = cursor == null ? 0 : int.parse(cursor);
    final end = (start + limit).clamp(0, all.length);
    return PageResult(
      all.sublist(start.clamp(0, all.length), end),
      nextCursor: end < all.length ? '$end' : '',
    );
  }

  /// A template or one of the account's own agents.
  Agent agent(FakeAccount account, String id) =>
      [...account.agents, ...templates].firstWhere(
        (agent) => agent.id == id,
        orElse: () => throw ApiException.known(ErrorCode.agentNotFound, 404),
      );

  // ---- sign-in and tokens ----

  TokenPair loginWithSms(String phone, String code) {
    if (code != smsCode) {
      throw ApiException.known(ErrorCode.authInvalidCode, 422);
    }
    final account =
        _find((user) => user.phone == phone) ??
        _create(
          phone: phone,
          nickname: '用户${phone.substring(phone.length - 4)}',
        );
    return _issue(account.user);
  }

  TokenPair registerWithEmail(String email, String password, String nickname) {
    final address = email.toLowerCase();
    if (_find((user) => user.email == address) != null) {
      throw ApiException.known(ErrorCode.authEmailTaken, 409);
    }
    return _issue(
      _create(email: address, nickname: nickname, password: password).user,
    );
  }

  TokenPair loginWithEmail(String email, String password) {
    final account = _find((user) => user.email == email.toLowerCase());
    if (account == null || account.password != password) {
      throw ApiException.known(ErrorCode.authInvalidCredentials, 422);
    }
    return _issue(account.user);
  }

  TokenPair refresh(String refreshToken) {
    final claims = _decode(refreshToken, 'refresh');
    if (claims == null ||
        claims.expired(now(), _refreshValidFrom) ||
        !_usedRefreshTokens.add(refreshToken)) {
      throw ApiException.known(ErrorCode.authRefreshTokenInvalid, 401);
    }
    refreshCount++;
    return _issue(_accountOf(claims).user);
  }

  /// Removes the account; its tokens stop working.
  void deleteAccount(String userId) {
    accounts.remove(userId);
    _deletedUsers.add(userId);
  }

  void logout(String refreshToken) => _usedRefreshTokens.add(refreshToken);

  FakeAccount authenticate(String? accessToken) {
    final claims = accessToken == null ? null : _decode(accessToken, 'access');
    if (claims == null) {
      throw ApiException.known(ErrorCode.authTokenInvalid, 401);
    }
    if (claims.expired(now(), _accessValidFrom)) {
      throw ApiException.known(ErrorCode.authTokenExpired, 401);
    }
    return _accountOf(claims);
  }

  /// For tests: the next authenticated call needs a refresh.
  void expireAccessTokens() => _accessValidFrom = ++_sequence;

  /// For tests: the next authenticated call ends the session.
  void expireAllTokens() => _accessValidFrom = _refreshValidFrom = ++_sequence;

  FakeAccount? _find(bool Function(User user) test) =>
      accounts.values.where((account) => test(account.user)).firstOrNull;

  FakeAccount _create({
    required String nickname,
    String? phone,
    String? email,
    String? password,
  }) {
    final user = User(
      id: newId(),
      phone: phone,
      email: email,
      nickname: nickname,
      createdAt: now().toUtc(),
    );
    return accounts[user.id] = FakeAccount(user: user, password: password);
  }

  TokenPair _issue(User user) {
    String token(String kind, Duration lifetime) {
      final payload = jsonEncode({
        'kind': kind,
        'user': user.toJson(),
        'exp': now().add(lifetime).millisecondsSinceEpoch,
        'seq': ++_sequence,
      });
      return 'fake.${base64Url.encode(utf8.encode(payload))}';
    }

    return TokenPair(
      accessToken: token('access', accessTokenLifetime),
      refreshToken: token('refresh', refreshTokenLifetime),
      expiresIn: accessTokenLifetime.inSeconds,
      user: user,
    );
  }

  _Claims? _decode(String token, String kind) {
    try {
      final json = jsonDecode(
        utf8.decode(base64Url.decode(token.substring('fake.'.length))),
      ) as Map<String, dynamic>;
      if (json['kind'] != kind) return null;
      return _Claims(
        user: User.fromJson(json['user'] as Map<String, dynamic>),
        expiresAt: DateTime.fromMillisecondsSinceEpoch(json['exp'] as int),
        sequence: json['seq'] as int,
      );
    } on Object {
      return null;
    }
  }

  /// Recreates accounts made before the app was restarted.
  FakeAccount _accountOf(_Claims claims) {
    if (_deletedUsers.contains(claims.user.id)) {
      throw ApiException.known(ErrorCode.authTokenInvalid, 401);
    }
    return accounts[claims.user.id] ??= FakeAccount(user: claims.user);
  }
}

class _Claims {
  const _Claims({
    required this.user,
    required this.expiresAt,
    required this.sequence,
  });

  final User user;
  final DateTime expiresAt;
  final int sequence;

  bool expired(DateTime now, int validFrom) =>
      !now.isBefore(expiresAt) || sequence < validFrom;
}
