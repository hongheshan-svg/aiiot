import 'dart:convert';
import 'dart:typed_data';

import '../api/generated/app_api.dart';
import '../api/page_result.dart';
import '../errors/api_exception.dart';
import 'fake_recordings.dart';
import 'fake_samples.dart';
import 'fake_seed.dart';

/// One device and everything the server knows about it.
class FakeDevice {
  FakeDevice({
    required this.detail,
    required this.shadow,
    required this.services,
    required this.firmware,
    this.behind = const [],
    this.quality = const {},
  });

  /// Its values, alarms and children are filled in when it is read, see
  /// `fake_devices.dart`.
  DeviceDetail detail;
  DeviceShadow shadow;
  List<ThingService> services;
  DeviceFirmware firmware;

  /// The devices behind a gateway that waits to be claimed.
  final List<FakeDevice> behind;

  /// Readings that are doubtful, by property.
  final Map<String, String> quality;

  /// Control over this device fails: what is written is withdrawn again, with
  /// [refusalCode] as the reason.
  bool refusesControl = false;
  String refusalCode = 'refused';

  /// As a server that cannot report or upgrade firmware yet.
  bool firmwareUnavailable = false;

  /// The code its owner added it with, which may be sent again.
  String? activationCode;

  /// When the app started an upgrade, which the fake then carries out.
  DateTime? upgradeStarted;
}

/// A cloned voice and, while it trains, how that will end.
class FakeClonedVoice {
  FakeClonedVoice(this.voice, {this.doneAt, this.failure});

  Voice voice;
  final DateTime? doneAt;
  final VoiceFailureCode? failure;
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
    List<FakeClonedVoice>? clonedVoices,
    List<Member>? members,
    List<Alarm>? alarms,
  }) : alarms = alarms ?? [],
       clonedVoices = clonedVoices ?? [],
       members = members ?? [],
       devices = devices ?? [],
       agents = agents ?? [],
       sessions = sessions ?? [],
       messages = messages ?? {};

  User user;
  final String? password;

  PushPreferences push = const PushPreferences(
    enabled: true,
    minSeverity: PushPreferencesMinSeverity.info,
    quietHours: QuietHours(enabled: true, start: '22:00', end: '08:00'),
    timezone: null,
    mutedDeviceIds: [],
  );

  /// Newest first.
  final List<Alarm> alarms;
  final List<FakeDevice> devices;

  /// The user's own agents; templates are in [FakeBackend.templates].
  final List<Agent> agents;
  final List<ChatSession> sessions;

  /// By session id.
  final Map<String, List<ChatMessage>> messages;

  /// Newest first.
  final List<FakeClonedVoice> clonedVoices;

  /// Oldest first.
  final List<Member> members;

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

  /// A customer with gateways and meters.
  static const plantPhone = '+8613800138001';

  /// One device of each kind.
  static const mixedPhone = '+8613800138002';

  /// The language of the latest request, for the names the server localises.
  String language = 'zh';

  /// Entering this code reports that it has expired.
  static const expiredActivationCode = '000000';

  /// Entering this code reports that the device has an owner.
  static const boundActivationCode = '111111';

  static const accessTokenLifetime = Duration(minutes: 15);
  static const refreshTokenLifetime = Duration(days: 30);

  final DateTime Function() now;
  final Map<String, FakeAccount> accounts = {};

  /// Registered for pushes, by installation id.
  final Map<String, ({String user, PushPhoneRegistration$Request phone})>
  phones = {};
  final List<Agent> templates = [];
  final List<Voice> voices = [];

  /// Devices announcing an activation code, by code.
  final Map<String, FakeDevice> waitingDevices = {};

  /// Whether the brand lets users create and change characters. Tests turn it
  /// off to get the server's refusal.
  bool customAgents = true;

  // The brand's voice features; tests turn them off.
  bool voiceClone = true;
  bool voiceprint = true;
  int voiceCloneLimit = 3;

  /// How long a cloned voice trains.
  Duration trainingTime = const Duration(seconds: 8);

  /// How voices cloned from now on will fail; null lets them succeed.
  VoiceFailureCode? trainingFailure;

  /// Refuse every clone or enrolment with this, such as `audio.too_noisy`.
  ApiException? cloneRefusal;
  ApiException? enrolRefusal;

  /// A voice name holding this word is refused as too noisy, and a member of
  /// this name as another speaker: the failures, without a test.
  static const noisyWord = '噪音';
  static const mismatchName = '对不上';

  /// Texts holding this word are refused by moderation.
  static const rejectedWord = '违规';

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

  // ---- voices ----

  static const _sampleTone = 330;

  /// Finishes the training whose time has come.
  void _train(FakeAccount account) {
    for (final cloned in account.clonedVoices) {
      final done = cloned.doneAt;
      if (cloned.voice.status != VoiceStatus.training ||
          done == null ||
          now().isBefore(done)) {
        continue;
      }
      cloned.voice = cloned.failure == null
          ? cloned.voice.copyWith(
              status: VoiceStatus.ready,
              sampleUrl: fakeSample(_sampleTone),
            )
          : cloned.voice.copyWith(
              status: VoiceStatus.failed,
              failureCode: cloned.failure,
            );
    }
  }

  List<Voice> clonedVoices(FakeAccount account) {
    _train(account);
    return [for (final cloned in account.clonedVoices) cloned.voice];
  }

  /// The user's voices first, then the preset ones.
  List<Voice> allVoices(FakeAccount account) => [
    ...clonedVoices(account),
    ...voices,
  ];

  Voice voice(FakeAccount account, String id) => allVoices(account).firstWhere(
    (voice) => voice.id == id,
    orElse: () => throw ApiException.known(ErrorCode.voiceNotFound, 404),
  );

  Voice cloneVoice(
    FakeAccount account, {
    required Uint8List wav,
    required String name,
    required String language,
    required bool consent,
  }) {
    if (!voiceClone) {
      throw ApiException.known(ErrorCode.appFeatureDisabled, 403);
    }
    if (!consent || name.isEmpty || name.length > 16) {
      throw ApiException.known(ErrorCode.requestValidationFailed, 422);
    }
    checkRecording(
      wav,
      min: const Duration(seconds: 10),
      max: const Duration(seconds: 60),
      maxBytes: 10000000,
    );
    if (cloneRefusal case final refusal?) throw refusal;
    if (name.contains(noisyWord)) {
      throw ApiException.known(ErrorCode.audioTooNoisy, 422);
    }
    final used = clonedVoices(account)
        .where((voice) => voice.status != VoiceStatus.failed)
        .length;
    if (used >= voiceCloneLimit) {
      throw ApiException.known(ErrorCode.voiceLimitReached, 409);
    }
    final created = Voice(
      id: newId(),
      name: name,
      gender: VoiceGender.neutral,
      language: language,
      tags: const [],
      kind: VoiceKind.cloned,
      status: VoiceStatus.training,
      consentedAt: now().toUtc(),
    );
    account.clonedVoices.insert(
      0,
      FakeClonedVoice(
        created,
        doneAt: now().add(trainingTime),
        failure: trainingFailure,
      ),
    );
    return created;
  }

  /// Also while the feature is off.
  void deleteVoice(FakeAccount account, String id) {
    if (voice(account, id).kind == VoiceKind.preset) {
      throw ApiException.known(ErrorCode.voicePresetReadOnly, 403);
    }
    account.clonedVoices.removeWhere((cloned) => cloned.voice.id == id);
    for (var i = 0; i < account.agents.length; i++) {
      if (account.agents[i].voiceId == id) {
        account.agents[i] = account.agents[i].copyWith(voiceId: null);
      }
    }
  }

  // ---- family members and voiceprints ----

  Member member(FakeAccount account, String id) => account.members.firstWhere(
    (member) => member.id == id,
    orElse: () => throw ApiException.known(ErrorCode.memberNotFound, 404),
  );

  void _requireVoiceprint() {
    if (!voiceprint) {
      throw ApiException.known(ErrorCode.appFeatureDisabled, 403);
    }
  }

  static String _memberName(String name) {
    final trimmed = name.trim();
    if (trimmed.isEmpty || trimmed.length > 16) {
      throw ApiException.known(ErrorCode.requestValidationFailed, 422);
    }
    if (trimmed.contains(rejectedWord)) {
      throw ApiException.known(ErrorCode.memberContentRejected, 422);
    }
    return trimmed;
  }

  Member createMember(
    FakeAccount account, {
    required String name,
    required MemberRole role,
  }) {
    _requireVoiceprint();
    final accepted = _memberName(name);
    if (account.members.length >= 10) {
      throw ApiException.known(ErrorCode.memberLimitReached, 409);
    }
    final time = now().toUtc();
    final created = Member(
      id: newId(),
      name: accepted,
      role: role,
      voiceprint: const Voiceprint(state: VoiceprintState.none),
      createdAt: time,
      updatedAt: time,
    );
    account.members.add(created);
    return created;
  }

  Member _replace(FakeAccount account, Member changed) {
    final updated = changed.copyWith(updatedAt: now().toUtc());
    account.members[account.members.indexWhere(
          (member) => member.id == changed.id,
        )] =
        updated;
    return updated;
  }

  Member updateMember(
    FakeAccount account,
    String id, {
    String? name,
    MemberRole? role,
  }) {
    _requireVoiceprint();
    final current = member(account, id);
    final changedRole = role != null && role != current.role;
    final updated = _replace(
      account,
      current.copyWith(
        name: name == null ? current.name : _memberName(name),
        role: role ?? current.role,
        voiceprint: changedRole
            ? const Voiceprint(state: VoiceprintState.none)
            : current.voiceprint,
      ),
    );
    releaseVoiceLocks(account);
    return updated;
  }

  /// Also while the feature is off.
  void deleteMember(FakeAccount account, String id) {
    account.members.remove(member(account, id));
    for (final messages in account.messages.values) {
      for (var i = 0; i < messages.length; i++) {
        if (messages[i].speakerMemberId == id) {
          messages[i] = messages[i].copyWith(speakerMemberId: null);
        }
      }
    }
    releaseVoiceLocks(account);
  }

  Member enrolVoiceprint(
    FakeAccount account,
    String id, {
    required List<Uint8List> recordings,
    required bool consent,
  }) {
    _requireVoiceprint();
    final current = member(account, id);
    if (!consent || recordings.length != 3) {
      throw ApiException.known(ErrorCode.requestValidationFailed, 422);
    }
    for (final wav in recordings) {
      checkRecording(
        wav,
        min: const Duration(seconds: 2),
        max: const Duration(seconds: 10),
        maxBytes: 2000000,
      );
    }
    if (enrolRefusal case final refusal?) throw refusal;
    if (current.name == mismatchName) {
      throw ApiException.known(ErrorCode.voiceprintSpeakerMismatch, 422);
    }
    return _replace(
      account,
      current.copyWith(
        voiceprint: Voiceprint(
          state: VoiceprintState.enrolled,
          consentedAt: now().toUtc(),
        ),
      ),
    );
  }

  /// Also while the feature is off, and when there is none.
  void deleteVoiceprint(FakeAccount account, String id) {
    _replace(
      account,
      member(
        account,
        id,
      ).copyWith(voiceprint: const Voiceprint(state: VoiceprintState.none)),
    );
    releaseVoiceLocks(account);
  }

  bool hasVoiceprint(FakeAccount account) => account.members.any(
    (member) => member.voiceprint.state == VoiceprintState.enrolled,
  );

  /// Without an enrolled voiceprint no toy of the owner stays locked.
  void releaseVoiceLocks(FakeAccount account) {
    if (hasVoiceprint(account)) return;
    for (final device in account.devices) {
      if (device.detail.bindingRole == BindingRole.owner) {
        device.detail = device.detail.copyWith(voiceLock: VoiceLock.off);
      }
    }
  }

  // ---- firmware ----

  /// Moves an upgrade the app started along: an online toy downloads, installs
  /// and reports the new version; an offline one stays pending.
  DeviceFirmware firmware(FakeDevice device) {
    final started = device.upgradeStarted;
    final release = device.firmware.available;
    if (started == null || release == null || !device.detail.online) {
      return device.firmware;
    }
    final elapsed = now().difference(started);
    if (elapsed >= const Duration(seconds: 20)) {
      device
        ..upgradeStarted = null
        ..detail = device.detail.copyWith(firmwareVersion: release.version)
        ..firmware = DeviceFirmware(currentVersion: release.version);
    } else if (elapsed >= const Duration(seconds: 6)) {
      device.firmware = device.firmware.copyWith(
        upgradeStatus: elapsed >= const Duration(seconds: 14)
            ? FirmwareUpgradeStatus.succeeded
            : FirmwareUpgradeStatus.downloading,
      );
    }
    return device.firmware;
  }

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
