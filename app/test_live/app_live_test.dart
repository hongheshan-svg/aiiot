// The app's data layer against a real server, in the order a parent would meet
// it. Run with tool/live.sh. Later tests build on what earlier ones did.

import 'dart:io';

import 'package:aiiot_app/app/modules.dart';
import 'package:aiiot_app/core/api/api.dart';
import 'package:aiiot_app/core/brand/brand_config.dart';
import 'package:aiiot_app/core/brand/brand_controller.dart';
import 'package:aiiot_app/core/config/app_config.dart';
import 'package:aiiot_app/core/errors/error_messages.dart';
import 'package:aiiot_app/core/modules/module_registry.dart';
import 'package:aiiot_app/core/preferences/app_preferences.dart';
import 'package:aiiot_app/core/session/session_store.dart';
import 'package:aiiot_app/core/storage/key_value_store.dart';
import 'package:aiiot_app/core/uploads/image_uploader.dart';
import 'package:aiiot_app/features/alarms/data/alarms_repository_provider.dart';
import 'package:aiiot_app/features/auth/data/auth_repository_provider.dart';
import 'package:aiiot_app/features/auth/data/auth_service.dart';
import 'package:aiiot_app/features/auth/presentation/auth_widgets.dart';
import 'package:aiiot_app/features/devices/data/devices_repository_provider.dart';
import 'package:aiiot_app/features/devices/presentation/device_controllers.dart';
import 'package:aiiot_app/features/devices/presentation/devices_controller.dart';
import 'package:aiiot_app/features/devices/presentation/service_form.dart';
import 'package:aiiot_app/features/profile/data/profile_repository_provider.dart';
import 'package:aiiot_app/modules/toy/agents/data/agents_repository_provider.dart';
import 'package:aiiot_app/modules/toy/agents/presentation/agents_providers.dart';
import 'package:aiiot_app/modules/toy/chats/data/chats_repository_provider.dart';
import 'package:aiiot_app/modules/toy/chats/presentation/chats_controllers.dart';
import 'package:aiiot_app/modules/toy/members/data/members_repository_provider.dart';
import 'package:aiiot_app/modules/toy/voices/data/voices_repository_provider.dart';
import 'package:aiiot_app/modules/toy/wake/data/wake_providers.dart';
import 'package:aiiot_app/modules/toy/wake/domain/wake_repository.dart';
import 'package:dio/dio.dart';
import 'package:flutter/widgets.dart' show Color, Locale;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart' show ProviderListenable;
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart' show ThemeMode;

import 'support.dart';

const _email = 'parent@example.com';
const _password = 'live-suite-password';
const _phone = '+8613800000000';
const _openMac = '02:00:00:00:00:01';
const _closedMac = '02:00:00:00:00:02';
const _volumeTool = 'self.audio_speaker.set_volume';

/// A picture of the app's own. The server reads and re-encodes it.
final _png = File('android/app/src/main/res/mipmap-xxxhdpi/ic_launcher.png')
    .readAsBytesSync();

void main() {
  late ProviderContainer app;

  /// What a page watching [provider] would get.
  Future<T> load<T>(
    ProviderListenable<Object?> provider,
    ProviderListenable<Future<T>> future,
  ) async {
    final subscription = app.listen(provider, (_, _) {});
    try {
      return await app.read(future);
    } finally {
      subscription.close();
    }
  }

  SessionStore session() => app.read(sessionStoreProvider);

  setUpAll(() {
    app = ProviderContainer(
      overrides: [
        modulesOverride(),
        appConfigProvider.overrideWithValue(
          AppConfig(
            backend: Backend.http,
            apiBaseUrl: env('AIIOT_LIVE_BASE_URL'),
            appKey: env('AIIOT_LIVE_APP_KEY'),
          ),
        ),
        secureStoreProvider.overrideWithValue(MemoryKeyValueStore()),
        plainStoreProvider.overrideWithValue(MemoryKeyValueStore()),
        platformLocaleProvider.overrideWithValue(const Locale('zh', 'CN')),
        initialBrandProvider.overrideWithValue(
          const BrandConfig(
            name: 'before the server answered',
            primaryColor: Color(0xFF000000),
            themeMode: ThemeMode.light,
            features: {},
          ),
        ),
      ],
      retry: (_, _) => null,
    );
    app.listen(sessionStoreProvider, (_, _) {});
    app.listen(devicesControllerProvider, (_, _) {});
  });

  tearDownAll(() async {
    await Toy.stopAll();
    app.dispose();
  });

  test('the brand', () async {
    await app.read(brandProvider.notifier).refresh();
    final brand = app.read(brandProvider);
    expect(brand.name, isNot('before the server answered'));
    expect(brand.has(BrandFeature.emailLogin), isTrue);
    expect(brand.has(BrandFeature.smsLogin), isTrue);
    expect(brand.has(BrandFeature.customAgents), isTrue);
    expect(brand.has(BrandFeature.voiceprint), isFalse);
    expect(brand.has(BrandFeature.voiceClone), isFalse);
    expect(brand.phoneCallingCodes, ['+86']);
  });

  group('signing in', () {
    test('registers and signs in with e-mail', () async {
      final auth = app.read(authServiceProvider);
      await auth.registerWithEmail(
        email: _email,
        password: _password,
        nickname: 'Parent',
      );
      final id = session().current!.user.id;
      await auth.signOut();
      expect(session().current, isNull);
      await expectLater(
        auth.registerWithEmail(
          email: _email,
          password: _password,
          nickname: 'Parent',
        ),
        throwsCode(ErrorCode.authEmailTaken),
      );
      await expectLater(
        auth.loginWithEmail(email: _email, password: 'not the password'),
        throwsCode(ErrorCode.authInvalidCredentials),
      );
      await auth.loginWithEmail(email: _email, password: _password);
      expect(session().current!.user.id, id);
    });

    test('signs in by SMS with the development code', () async {
      final auth = app.read(authServiceProvider);
      final repository = app.read(authRepositoryProvider);
      await auth.signOut();
      expect(normalizePhone('138 0000 0000'), _phone);
      await expectLater(
        repository.sendSmsCode('+12025550100'),
        throwsCode(ErrorCode.requestValidationFailed),
      );
      final sent = await repository.sendSmsCode(_phone);
      expect(sent.resendAfter, greaterThan(0));
      final outbox = File('${env('AIIOT_LIVE_DIR')}/data/dev-outbox.jsonl');
      final code = await eventually(
        () => outbox.existsSync()
            ? RegExp(r'(?<!\d)\d{6}(?!\d)')
                  .allMatches(
                    outbox
                            .readAsLinesSync()
                            .where((line) => line.contains(_phone))
                            .lastOrNull
                            ?.replaceAll(_phone, '') ??
                        '',
                  )
                  .lastOrNull
                  ?.group(0)
            : null,
        what: 'the code in the development outbox',
      );
      final wrong = code == '000000' ? '111111' : '000000';
      await expectLater(
        auth.loginWithSms(phone: _phone, code: wrong),
        throwsCode(ErrorCode.authInvalidCode),
      );
      await auth.loginWithSms(phone: _phone, code: code);
      expect(session().current!.user.phone, _phone);
      expect(session().current!.user.nickname, isNotEmpty);
      await auth.signOut();
      await auth.loginWithEmail(email: _email, password: _password);
    });

    test('refreshes a refused access token, once for all requests', () async {
      final before = session().current!;
      await session().save(
        Session(
          accessToken: 'stale',
          refreshToken: before.refreshToken,
          user: before.user,
        ),
      );
      final profile = app.read(profileRepositoryProvider);
      final users = await Future.wait([profile.get(), profile.get()]);
      expect(users.first.email, _email);
      expect(session().current!.accessToken, isNot('stale'));
      expect(session().current!.refreshToken, isNot(before.refreshToken));
    });
  });

  group('the account', () {
    test('changes the nickname and the language', () async {
      final profile = app.read(profileRepositoryProvider);
      final changed = await profile.update(nickname: '小满妈妈');
      expect(changed.nickname, '小满妈妈');
      final english = await profile.update(
        locale: const Locale('en').toLanguageTag(),
      );
      expect(english.locale, 'en');
      final chinese = await profile.update(
        locale: const Locale('zh', 'CN').toLanguageTag(),
      );
      expect(chinese.locale, 'zh-CN');
      expect((await profile.get()).nickname, '小满妈妈');
    });

    test('uploads a picture and uses it as avatar', () async {
      final url = await app
          .read(imageUploaderProvider)
          .upload(_png, fileName: 'avatar.png');
      final profile = app.read(profileRepositoryProvider);
      final user = await profile.update(avatarUrl: url);
      // The app shows it straight from the address, without a token.
      final shown = await Dio().get<List<int>>(
        user.avatarUrl!,
        options: Options(responseType: ResponseType.bytes),
      );
      expect(shown.statusCode, 200);
      expect(shown.headers.value('content-type'), startsWith('image/'));
      expect((await profile.update(avatarUrl: '')).avatarUrl ?? '', isEmpty);
    });
  });

  late String openToy;
  late String closedToy;
  late String usedCode;
  late Toy openSim;
  late Toy closedSim;

  group('adding toys', () {
    test('binds with the code the toy shows', () async {
      openSim = await Toy.start(
        product: env('AIIOT_LIVE_OPEN_PRODUCT'),
        mac: _openMac,
      );
      usedCode = await openSim.activationCode();
      final devices = app.read(devicesControllerProvider.notifier);
      await expectLater(
        devices.bind(
          activationCode: usedCode == '000000' ? '111111' : '000000',
        ),
        throwsCode(ErrorCode.deviceActivationCodeInvalid),
      );
      final device = await devices.bind(activationCode: usedCode, name: '小熊');
      openToy = device.id;
      expect(device.name, '小熊');
      expect(device.bindingRole, BindingRole.owner);
      expect(device.status, DeviceStatus.active);
      // The same parent sending the code again gets the same toy, once.
      final again = await devices.bind(activationCode: usedCode);
      expect(again.id, openToy);
      expect(again.name, '小熊');
      expect(
        app.read(devicesControllerProvider).value!.items.map((d) => d.id),
        [openToy],
      );

      closedSim = await Toy.start(
        product: env('AIIOT_LIVE_CLOSED_PRODUCT'),
        mac: _closedMac,
      );
      final second = await devices.bind(
        activationCode: await closedSim.activationCode(),
      );
      closedToy = second.id;
      // Without a name, the product's.
      expect(second.name, 'Closed toy');
      await openSim.talked();
      await closedSim.talked();
    });

    test('lists, reads and renames them', () async {
      final page = await app.read(devicesRepositoryProvider).list();
      expect(page.items.map((d) => d.id), [closedToy, openToy]);
      final provider = deviceProvider(openToy);
      final subscription = app.listen(provider, (_, _) {});
      final detail = await app.read(provider.future);
      // What the toy category declares.
      expect(
        detail.properties.map((p) => p.id),
        containsAll(['volume', 'brightness', 'battery']),
      );
      expect(
        detail.properties.firstWhere((p) => p.id == 'volume').type,
        ThingPropertyType.integer,
      );
      expect(detail.agent?.name, isNotEmpty);
      expect(detail.deviceKey, _openMac);
      await app.read(provider.notifier).rename('小满的熊');
      expect(app.read(provider).requireValue.name, '小满的熊');
      subscription.close();
      await expectLater(
        app
            .read(devicesRepositoryProvider)
            .get('0193f9a0-0000-7000-8000-000000000000'),
        throwsCode(ErrorCode.deviceNotFound),
      );
    });
  });

  group('controlling a toy', () {
    Future<DeviceShadow> writeVolume(String id, int volume) async {
      final provider = shadowProvider(id);
      final subscription = app.listen(provider, (_, _) {});
      await app.read(provider.future);
      await app.read(provider.notifier).set('volume', volume);
      final shadow = app.read(provider).requireValue;
      subscription.close();
      return shadow;
    }

    test('reads the shadow and writes a property', () async {
      final devices = app.read(devicesRepositoryProvider);
      // Read from the toy's tools once it has connected.
      await eventually(
        () async => (await devices.shadow(openToy)).reported['volume'],
        what: 'the volume of the toy',
      );
      final shadow = await writeVolume(openToy, 30);
      expect(shadow.desired['volume'] ?? shadow.reported['volume'], 30);
      await expectLater(
        devices.setProperties(openToy, {'volume': 101}),
        throwsCode(ErrorCode.requestValidationFailed),
      );
      await eventually(
        () async => (await devices.shadow(openToy)).reported['volume'] == 30
            ? true
            : null,
        what: 'the toy to confirm the volume',
      );
    });

    test('a write that the link forbids is withdrawn', () async {
      final shadow = await writeVolume(closedToy, 40);
      final failure = await eventually(() async {
        final now = await app.read(devicesRepositoryProvider).shadow(closedToy);
        return now.desired.containsKey('volume') ? null : now.failed?['volume'];
      }, what: 'the value to be withdrawn, with the reason');
      expect(failure.code, 'link_not_encrypted');
      expect(shadow.reported['volume'], isNull);
    });

    test('lists services and calls one', () async {
      final services = await load(
        servicesProvider(openToy),
        servicesProvider(openToy).future,
      );
      final service = services.firstWhere((s) => s.id == _volumeTool);
      final arguments = ServiceArgument.parse(service.inputSchema)!;
      expect(arguments.single.name, 'volume');
      final devices = app.read(devicesRepositoryProvider);
      await expectLater(
        devices.invoke(openToy, _volumeTool, {'volume': 101}),
        throwsCode(ErrorCode.requestValidationFailed),
      );
      await devices.invoke(openToy, _volumeTool, {'volume': 55});
      await eventually(
        () async => (await devices.shadow(openToy)).reported['volume'] == 55
            ? true
            : null,
        what: 'the volume the call set',
      );
    });

    test('says why a call over an unencrypted link is refused', () async {
      final devices = app.read(devicesRepositoryProvider);
      try {
        await devices.invoke(closedToy, _volumeTool, {'volume': 55});
        fail('the call was not refused');
      } on ApiException catch (error) {
        expect(error.code, ErrorCode.deviceServiceFailed.toJson());
        expect(
          errorMessageFor(error, language: 'en'),
          "The connection to the device isn't encrypted, so control is switched "
          'off.',
        );
      }
    });

    test('says that a toy which left is offline', () async {
      await closedSim.stop();
      final devices = app.read(devicesRepositoryProvider);
      await eventually(
        () async => (await devices.get(closedToy)).online ? null : true,
        what: 'the toy to be offline',
      );
      await expectLater(
        devices.invoke(closedToy, _volumeTool, {'volume': 1}),
        throwsCode(ErrorCode.deviceOffline),
      );
    });

    test('firmware of a toy', () async {
      // Not built yet, as the contract says.
      await expectLater(
        app.read(devicesRepositoryProvider).firmware(openToy),
        throwsCode(ErrorCode.firmwareUnavailable),
      );
    });
  });

  group('characters', () {
    test('creates, edits, assigns and deletes one', () async {
      final agents = app.read(agentsRepositoryProvider);
      final templates = await load(
        agentListProvider(AgentScope.template),
        agentListProvider(AgentScope.template).future,
      );
      expect(templates.items, isNotEmpty);
      expect(templates.items.first.personaPrompt, isNull);
      final voices = await load(
        voicesProvider(null),
        voicesProvider(null).future,
      );
      expect(voices.single.status, VoiceStatus.ready);

      // What the form sends for a new character that follows the toy.
      final created = await agents.create(
        AgentCreate(
          name: '故事熊',
          personaPrompt: '你是一只爱讲故事的熊。',
          description: '',
          greeting: '',
          language: '',
          voiceId: voices.single.id,
          memoryEnabled: true,
        ),
      );
      expect(created.language, isEmpty);
      expect(created.isTemplate, isFalse);
      var edited = await agents.update(
        created.id,
        const AgentUpdate(language: 'en-US', greeting: 'Hello!'),
      );
      expect(edited.language, 'en-US');
      edited = await agents.update(
        created.id,
        const AgentUpdate(language: '', greeting: '', voiceId: ''),
      );
      expect(edited.language, isEmpty);
      expect(edited.greeting, isEmpty);
      expect(edited.voiceId, isNull);

      final avatar = await app
          .read(imageUploaderProvider)
          .upload(_png, fileName: 'avatar.png');
      edited = await agents.update(created.id, AgentUpdate(avatarUrl: avatar));
      expect(edited.avatarUrl, isNotEmpty);

      final devices = app.read(devicesRepositoryProvider);
      final assigned = await devices.update(openToy, agentId: created.id);
      expect(assigned.agent?.id, created.id);
      expect((await agents.list(scope: AgentScope.mine)).items, hasLength(1));
      await expectLater(
        agents.update(
          templates.items.first.id,
          const AgentUpdate(name: 'Mine now'),
        ),
        throwsCode(ErrorCode.agentTemplateReadOnly),
      );
      await agents.delete(created.id);
      await expectLater(
        agents.get(created.id),
        throwsCode(ErrorCode.agentNotFound),
      );
      expect((await devices.get(openToy)).agent?.id, isNot(created.id));
    });
  });

  test('voices of a brand without cloning', () async {
    final voices = app.read(voicesRepositoryProvider);
    expect(await readClonedVoices(voices), isEmpty);
    final preset = (await load(
      voicesProvider(null),
      voicesProvider(null).future,
    )).single;
    expect((await voices.get(preset.id)).name, preset.name);
    await expectLater(
      voices.delete(preset.id),
      throwsCode(ErrorCode.voicePresetReadOnly),
    );
  });

  test('family members of a brand without voiceprints', () async {
    final members = app.read(membersRepositoryProvider);
    // Reading keeps working, so the page shows its "not available" state.
    expect(await load(membersProvider, membersProvider.future), isEmpty);
    await expectLater(
      members.create(name: '小满', role: MemberRole.child),
      throwsCode(ErrorCode.appFeatureDisabled),
    );
    await expectLater(
      app
          .read(devicesRepositoryProvider)
          .update(openToy, voiceLock: VoiceLock.soft),
      throwsCode(ErrorCode.appFeatureDisabled),
    );
  });

  group('conversations', () {
    late String deleted;
    late String kept;

    test('lists sessions and messages, and deletes a session', () async {
      await openSim.stop();
      openSim = await Toy.start(
        product: env('AIIOT_LIVE_OPEN_PRODUCT'),
        mac: _openMac,
      );
      await openSim.talked();
      final sessions = sessionsProvider(openToy);
      final subscription = app.listen(sessions, (_, _) {});
      final list = await eventually(() async {
        app.invalidate(sessions);
        final page = await app.read(sessions.future);
        return page.items.length >= 2 ? page : null;
      }, what: 'two conversations');
      deleted = list.items.first.id;
      kept = list.items.last.id;
      expect(list.items.first.deviceId, openToy);

      final messages = await eventually(() async {
        final page = await load(
          messagesProvider(kept),
          messagesProvider(kept).future,
        );
        return page.items.length >= 2 ? page.items : null;
      }, what: 'the messages');
      expect(messages.first.role, ChatRole.user);
      expect(messages.first.text, isNotEmpty);
      expect(messages.map((m) => m.role), contains(ChatRole.assistant));
      expect(
        (await load(sessionProvider(kept), sessionProvider(kept).future)).id,
        kept,
      );

      await app.read(chatsRepositoryProvider).deleteSession(deleted);
      app.read(sessions.notifier).remove(deleted);
      await app.read(sessions.notifier).refresh();
      expect(
        app.read(sessions).requireValue.items.map((s) => s.id),
        isNot(contains(deleted)),
      );
      await expectLater(
        app.read(chatsRepositoryProvider).session(deleted),
        throwsCode(ErrorCode.chatSessionNotFound),
      );
      subscription.close();
    });

    test('unbinding deletes the records, also after binding again', () async {
      final devices = app.read(devicesRepositoryProvider);
      final chats = app.read(chatsRepositoryProvider);
      await devices.unbind(openToy);
      await openSim.stop();
      await expectLater(
        devices.get(openToy),
        throwsCode(ErrorCode.deviceNotFound),
      );
      await expectLater(
        chats.sessions(openToy),
        throwsCode(ErrorCode.deviceNotFound),
      );
      await expectLater(
        chats.session(kept),
        throwsCode(ErrorCode.chatSessionNotFound),
      );
      await expectLater(
        chats.messages(kept),
        throwsCode(ErrorCode.chatSessionNotFound),
      );

      openSim = await Toy.start(
        product: env('AIIOT_LIVE_OPEN_PRODUCT'),
        mac: _openMac,
        turns: 0,
      );
      final again = await app
          .read(devicesControllerProvider.notifier)
          .bind(activationCode: await openSim.activationCode());
      expect(again.id, openToy);
      expect((await chats.sessions(openToy)).items, isEmpty);
      expect((await devices.shadow(openToy)).desired, isEmpty);
    });
  });

  group('wake word', () {
    WakeRepository wakes() => app.read(wakeRepositoryProvider);

    test('is offered with the sensitivity and two consents off', () async {
      final wake = await wakes().get(openToy);
      expect(wake.sensitivity, DeviceWakeWordSensitivity.medium);
      expect(wake.chosen, isNull);
      expect(wake.appliedToDevice, isFalse);
      expect(wake.recording.available, isTrue);
      expect(wake.recording.version, 'test-recording-1');
      expect(wake.recording.granted, isFalse);
      expect(wake.recording.count, 0);
      expect(wake.secondCheck.available, isTrue);
      expect(wake.secondCheck.version, 'test-check-1');
      expect(wake.secondCheck.granted, isFalse);
      expect(wake.secondCheck.providerId, 'fake');
      expect(wake.secondCheck.providerName, 'Test recogniser');
      expect(wake.secondCheck.state, WakeCheckState.none);
      expect(wake.recording.state, WakeRecordingState.none);
      expect(wake.recording.retentionDays, 180);
      expect(wake.secondCheck.keptByPlatform, isFalse);
      // The other product has the check off.
      expect((await wakes().get(closedToy)).secondCheck.available, isFalse);
    });

    test('changes the sensitivity and goes back to the default', () async {
      var wake = await wakes().setSensitivity(openToy, 'high');
      expect(wake.sensitivity, DeviceWakeWordSensitivity.high);
      expect(wake.chosen, isNotNull);
      wake = await wakes().setSensitivity(openToy, null);
      expect(wake.sensitivity, DeviceWakeWordSensitivity.medium);
      expect(wake.chosen, isNull);
    });

    test('takes each consent apart and only for the current text', () async {
      for (final (kind, code) in [
        (WakeConsentKind.check, ErrorCode.wakeCheckConsentOutdated),
        (WakeConsentKind.recording, ErrorCode.wakeRecordingConsentOutdated),
      ]) {
        await expectLater(
          wakes().grant(
            openToy,
            kind,
            version: 'an-older-text',
            provider: 'fake',
          ),
          throwsCode(code),
        );
      }
      await expectLater(
        wakes().grant(
          openToy,
          WakeConsentKind.check,
          version: 'test-check-1',
          provider: 'another',
        ),
        throwsCode(ErrorCode.wakeCheckProviderChanged),
      );
      expect((await wakes().get(openToy)).secondCheck.granted, isFalse);
      var wake = await wakes().grant(
        openToy,
        WakeConsentKind.check,
        version: 'test-check-1',
        provider: 'fake',
      );
      expect(wake.secondCheck.state, WakeCheckState.given);
      expect(wake.secondCheck.granted, isTrue);
      expect(wake.recording.granted, isFalse);
      wake = await wakes().grant(
        openToy,
        WakeConsentKind.recording,
        version: 'test-recording-1',
      );
      expect(wake.recording.granted, isTrue);
    });

    /// The toy wakes from standby, which sends the sound of the word.
    Future<void> wakeAndRecord() async {
      await openSim.stop();
      openSim = await Toy.start(
        product: env('AIIOT_LIVE_OPEN_PRODUCT'),
        mac: _openMac,
        wakeWord: '你好小伴',
      );
      await openSim.talked();
      await eventually(() async {
        final wake = await wakes().get(openToy);
        return wake.recording.count > 0 ? true : null;
      }, what: 'a recording');
    }

    test('revoking recording deletes what was recorded', () async {
      await wakeAndRecord();
      await wakes().revoke(openToy, WakeConsentKind.recording);
      var wake = await wakes().get(openToy);
      expect(wake.recording.granted, isFalse);
      expect(wake.recording.count, 0);
      expect(wake.secondCheck.granted, isTrue);
      await wakes().revoke(openToy, WakeConsentKind.check);
      wake = await wakes().get(openToy);
      expect(wake.secondCheck.granted, isFalse);
      // Nothing to withdraw is fine.
      await wakes().revoke(openToy, WakeConsentKind.check);
    });

    test('unbinding ends both consents and deletes the recordings', () async {
      await wakes().setSensitivity(openToy, 'low');
      await wakes().grant(
        openToy,
        WakeConsentKind.check,
        version: 'test-check-1',
        provider: 'fake',
      );
      await wakes().grant(
        openToy,
        WakeConsentKind.recording,
        version: 'test-recording-1',
      );
      await wakeAndRecord();
      await app.read(devicesRepositoryProvider).unbind(openToy);
      await openSim.stop();
      await expectLater(
        wakes().get(openToy),
        throwsCode(ErrorCode.deviceNotFound),
      );
      openSim = await Toy.start(
        product: env('AIIOT_LIVE_OPEN_PRODUCT'),
        mac: _openMac,
        turns: 0,
      );
      await app
          .read(devicesControllerProvider.notifier)
          .bind(activationCode: await openSim.activationCode());
      final wake = await wakes().get(openToy);
      expect(wake.chosen, isNull);
      expect(wake.recording.granted, isFalse);
      expect(wake.recording.count, 0);
      expect(wake.secondCheck.granted, isFalse);
    });
  });

  group('a gateway and a product without a module', () {
    late String gateway;
    late String meter;

    test('claims the gateway with its code', () async {
      final devices = app.read(devicesControllerProvider.notifier);
      await expectLater(
        devices.bind(activationCode: '00000-00000-00000-00000'),
        throwsCode(ErrorCode.deviceActivationCodeInvalid),
      );
      final device = await devices.bind(
        activationCode: env('AIIOT_LIVE_GATEWAY_CODE').toLowerCase(),
      );
      gateway = device.id;
      expect(device.display.module, 'industrial_gateway');
      expect(device.childCount, 1);
      // Listed once, its meter behind it.
      final home = await app.read(devicesRepositoryProvider).list();
      expect(home.items.map((d) => d.id), contains(gateway));
      final children = await app
          .read(devicesRepositoryProvider)
          .children(gateway);
      final pump = children.items.single;
      meter = pump.id;
      expect(pump.parentId, gateway);
      expect(home.items.map((d) => d.id), isNot(contains(meter)));
      // Its binding is the gateway's.
      await expectLater(
        app.read(devicesRepositoryProvider).unbind(meter),
        throwsCode(ErrorCode.deviceBoundThroughGateway),
      );
    });

    test('reads the meter and its history', () async {
      final devices = app.read(devicesRepositoryProvider);
      await eventually(
        () async => (await devices.shadow(meter)).reported['voltage'],
        what: 'the voltage of the meter',
      );
      final from = DateTime.now().toUtc().subtract(const Duration(hours: 1));
      await eventually(() async {
        final history = await devices.history(
          meter,
          property: 'voltage',
          from: from,
        );
        return history.points.isEmpty ? null : true;
      }, what: 'a sample in the history');
      final bucketed = await devices.history(
        meter,
        property: 'voltage',
        from: from,
        width: 900,
      );
      expect(bucketed.widthSeconds, 900);
      expect(bucketed.buckets, isNotEmpty);
      final detail = await devices.get(meter);
      expect(detail.display.module, 'modbus_meter');
      expect(detail.display.sections, isNotEmpty);
    });

    test('shows the alarm and acknowledges it', () async {
      final alarms = app.read(alarmsRepositoryProvider);
      final alarm = await eventually(
        () async => (await alarms.list(active: true)).items.firstOrNull,
        what: 'the alarm',
      );
      expect(alarm.deviceId, meter);
      expect(alarm.property, 'voltage');
      expect(alarm.threshold, 250);
      expect(alarm.severity.toJson(), 'critical');
      expect(
        (await alarms.list(active: true, deviceId: gateway)).items,
        isNotEmpty,
      );
      final answered = await alarms.acknowledge(alarm.id);
      expect(answered.acknowledgedBy, AlarmAcknowledgedBy.user);
      final listed = await app.read(devicesRepositoryProvider).get(gateway);
      expect(listed.activeAlarms, 1);
    });

    test('a control over the unencrypted link is refused', () async {
      final provider = shadowProvider(meter);
      final subscription = app.listen(provider, (_, _) {});
      await app.read(provider.future);
      await app.read(provider.notifier).set('setpoint', 23.5);
      final failure = await eventually(() async {
        final now = await app.read(devicesRepositoryProvider).shadow(meter);
        return now.desired.containsKey('setpoint')
            ? null
            : now.failed?['setpoint'];
      }, what: 'the value to be withdrawn, with the reason');
      expect(failure.code, 'link_not_encrypted');
      subscription.close();
    });

    test('a control the product lets pass reaches the meter', () async {
      final devices = app.read(devicesRepositoryProvider);
      final pond = await app
          .read(devicesControllerProvider.notifier)
          .bind(activationCode: env('AIIOT_LIVE_OPEN_GATEWAY_CODE'));
      final aerator = (await devices.children(pond.id)).items.single.id;
      await eventually(
        () async => (await devices.shadow(aerator)).reported['voltage'],
        what: 'the meter to report',
      );
      final provider = shadowProvider(aerator);
      final subscription = app.listen(provider, (_, _) {});
      await app.read(provider.future);
      await app.read(provider.notifier).set('setpoint', 23.5);
      await eventually(() async {
        final now = await devices.shadow(aerator);
        return now.reported['setpoint'] == 23.5 ? true : null;
      }, what: 'the meter to confirm the setpoint');
      subscription.close();
    });

    test('draws a product without a module from what is sent', () async {
      final devices = app.read(devicesControllerProvider.notifier);
      final box = await devices.bind(
        activationCode: env('AIIOT_LIVE_BOX_CODE'),
      );
      expect(box.display.module, 'generic');
      expect(app.read(moduleRegistryProvider).of(box.display.module).names, {
        'generic',
      });
      expect(box.display.words.bind, isNotEmpty);
      expect(box.display.card.map((p) => p.id), ['level', 'open']);
      final detail = await app.read(devicesRepositoryProvider).get(box.id);
      expect(detail.display.sections, isNotEmpty);
      final services = await app
          .read(devicesRepositoryProvider)
          .services(box.id);
      expect(services.single.named, isFalse);
    });
  });

  test('deleting the account ends its tokens', () async {
    final before = session().current!;
    final profile = app.read(profileRepositoryProvider);
    await profile.deleteAccount();
    // The app still holds the tokens: they must be refused, and that must end
    // the session.
    await expectLater(profile.get(), throwsA(isA<ApiException>()));
    expect(session().current, isNull);
    expect(session().lastEnd, SessionEnd.expired);
    await session().save(before);
    await expectLater(profile.get(), throwsA(isA<ApiException>()));
    expect(session().current, isNull);
    await expectLater(
      app
          .read(authServiceProvider)
          .loginWithEmail(email: _email, password: _password),
      throwsCode(ErrorCode.authInvalidCredentials),
    );
  });
}
