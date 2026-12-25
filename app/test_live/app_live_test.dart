// The app's data layer against a real server, in the order a parent would meet
// it. Run with tool/live.sh. Later tests build on what earlier ones did.

import 'dart:io';

import 'package:aiiot_app/core/api/api.dart';
import 'package:aiiot_app/core/brand/brand_config.dart';
import 'package:aiiot_app/core/brand/brand_controller.dart';
import 'package:aiiot_app/core/config/app_config.dart';
import 'package:aiiot_app/core/errors/error_messages.dart';
import 'package:aiiot_app/core/preferences/app_preferences.dart';
import 'package:aiiot_app/core/session/session_store.dart';
import 'package:aiiot_app/core/storage/key_value_store.dart';
import 'package:aiiot_app/core/uploads/image_uploader.dart';
import 'package:aiiot_app/features/agents/data/agents_repository_provider.dart';
import 'package:aiiot_app/features/agents/presentation/agents_providers.dart';
import 'package:aiiot_app/features/auth/data/auth_repository_provider.dart';
import 'package:aiiot_app/features/auth/data/auth_service.dart';
import 'package:aiiot_app/features/auth/presentation/auth_widgets.dart';
import 'package:aiiot_app/features/chats/data/chats_repository_provider.dart';
import 'package:aiiot_app/features/chats/presentation/chats_controllers.dart';
import 'package:aiiot_app/features/devices/data/devices_repository_provider.dart';
import 'package:aiiot_app/features/devices/presentation/device_controllers.dart';
import 'package:aiiot_app/features/devices/presentation/devices_controller.dart';
import 'package:aiiot_app/features/devices/presentation/service_form.dart';
import 'package:aiiot_app/features/members/data/members_repository_provider.dart';
import 'package:aiiot_app/features/profile/data/profile_repository_provider.dart';
import 'package:aiiot_app/features/voices/data/voices_repository_provider.dart';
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
      // The contract only says that a code is usable once; the server says who
      // has the toy, which is one of the codes listed for this operation.
      await expectLater(
        devices.bind(activationCode: usedCode),
        throwsCode(ErrorCode.deviceAlreadyBound),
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
      expect(detail.properties.single.id, 'volume');
      expect(detail.properties.single.type, ThingPropertyType.integer);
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
    Future<void> writeVolume(String id, int volume) async {
      final provider = shadowProvider(id);
      final subscription = app.listen(provider, (_, _) {});
      await app.read(provider.future);
      await app.read(provider.notifier).set('volume', volume);
      final shadow = app.read(provider).requireValue;
      expect(shadow.desired['volume'] ?? shadow.reported['volume'], volume);
      subscription.close();
    }

    Future<bool> confirmed(String id, int volume) async {
      final devices = app.read(devicesRepositoryProvider);
      final end = DateTime.now().add(const Duration(seconds: 5));
      while (DateTime.now().isBefore(end)) {
        if ((await devices.shadow(id)).reported['volume'] == volume) {
          return true;
        }
        await Future<void>.delayed(const Duration(milliseconds: 500));
      }
      return false;
    }

    test('reads the shadow and writes a property', () async {
      final devices = app.read(devicesRepositoryProvider);
      final before = await devices.shadow(openToy);
      expect(before.reported, isEmpty);
      await writeVolume(openToy, 30);
      await expectLater(
        devices.setProperties(openToy, {'volume': 101}),
        throwsCode(ErrorCode.requestValidationFailed),
      );
      await expectedFailure(
        'server: the xiaozhi adapter sends no property writes to the toy, so '
        'the value is never confirmed',
        () async => expect(await confirmed(openToy, 30), isTrue),
      );
    });

    test('a write that the link forbids stays pending', () async {
      // Accepted and stored, as the contract says. Nothing in the API tells
      // the app that it will never reach the toy.
      await writeVolume(closedToy, 40);
      expect(await confirmed(closedToy, 40), isFalse);
      final shadow = await app
          .read(devicesRepositoryProvider)
          .shadow(closedToy);
      expect(shadow.desired['volume'], 40);
    });

    test('lists services and calls one', () async {
      final services = await load(
        servicesProvider(openToy),
        servicesProvider(openToy).future,
      );
      expect(services.single.id, _volumeTool);
      final arguments = ServiceArgument.parse(services.single.inputSchema)!;
      expect(arguments.single.name, 'volume');
      final devices = app.read(devicesRepositoryProvider);
      await expectLater(
        devices.invoke(openToy, _volumeTool, {'volume': 101}),
        throwsCode(ErrorCode.requestValidationFailed),
      );
      await expectedFailure(
        'server: service calls are not carried to the MCP tools of a xiaozhi '
        'toy (device.service_failed, unsupported)',
        () async => devices.invoke(openToy, _volumeTool, {'volume': 55}),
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
          "The connection to the toy isn't encrypted, so control is switched "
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
      await expectedFailure(
        'server: getDeviceFirmware is not implemented',
        () async => app.read(devicesRepositoryProvider).firmware(openToy),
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
