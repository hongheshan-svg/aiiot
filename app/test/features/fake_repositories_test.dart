import 'package:aiiot_app/core/api/api.dart';
import 'package:aiiot_app/core/fake/fake_seed.dart';
import 'package:aiiot_app/features/devices/data/devices_repository_provider.dart';
import 'package:aiiot_app/features/profile/data/profile_repository_provider.dart';
import 'package:aiiot_app/modules/toy/agents/data/agents_repository_provider.dart';
import 'package:aiiot_app/modules/toy/chats/data/chats_repository_provider.dart';
import 'package:flutter_test/flutter_test.dart';

import '../support/harness.dart';

/// The fakes behave like the contract says, across features.
void main() {
  late Harness app;

  setUp(() async {
    app = Harness();
    await app.signIn();
  });

  test(
    'settings reach an online toy at once and wait for an offline one',
    () async {
      final devices = app.container.read(devicesRepositoryProvider);
      final online = await devices.setProperties(FakeSeed.bearId, {
        'volume': 60,
      });
      expect(online.reported['volume'], 60);
      expect(online.desired, isEmpty);

      final offline = await devices.setProperties(FakeSeed.rocketId, {
        'volume': 60,
      });
      expect(offline.reported['volume'], 50);
      expect(offline.desired, {'volume': 60});

      await expectLater(
        devices.setProperties(FakeSeed.bearId, {'battery': 100}),
        throwsCode(ErrorCode.requestValidationFailed),
      );
    },
  );

  test('services answer online and fail offline', () async {
    final devices = app.container.read(devicesRepositoryProvider);
    const service = 'self.audio_speaker.set_volume';
    expect(
      await devices.invoke(FakeSeed.bearId, service, {'volume': 20}),
      true,
    );
    expect((await devices.shadow(FakeSeed.bearId)).reported['volume'], 20);
    await expectLater(
      devices.invoke(FakeSeed.rocketId, service, {'volume': 20}),
      throwsCode(ErrorCode.deviceOffline),
    );
  });

  test('an unbound toy and its conversations are gone', () async {
    final devices = app.container.read(devicesRepositoryProvider);
    await devices.unbind(FakeSeed.bearId);
    await expectLater(
      devices.get(FakeSeed.bearId),
      throwsCode(ErrorCode.deviceNotFound),
    );
    await expectLater(
      app.container.read(chatsRepositoryProvider).sessions(FakeSeed.bearId),
      throwsCode(ErrorCode.deviceNotFound),
    );
  });

  test('own agents can be created, changed, used and deleted', () async {
    final agents = app.container.read(agentsRepositoryProvider);
    final devices = app.container.read(devicesRepositoryProvider);
    final created = await agents.create(
      const AgentCreate(name: '小厨师', personaPrompt: '你爱做饭'),
    );
    expect((await agents.list(scope: AgentScope.mine)).items.first, created);

    await devices.update(FakeSeed.bearId, agentId: created.id);
    await agents.update(created.id, const AgentUpdate(name: '大厨师'));
    expect((await devices.get(FakeSeed.bearId)).agent?.name, '大厨师');

    await agents.delete(created.id);
    expect((await devices.get(FakeSeed.bearId)).agent?.name, '故事熊');
    await expectLater(
      agents.get(created.id),
      throwsCode(ErrorCode.agentNotFound),
    );
  });

  test('templates are read-only and hide their prompt', () async {
    final agents = app.container.read(agentsRepositoryProvider);
    final templates = await agents.list(scope: AgentScope.template);
    expect(templates.items, hasLength(4));
    expect(
      templates.items.map((agent) => agent.personaPrompt),
      everyElement(isNull),
    );
    await expectLater(
      agents.delete(templates.items.first.id),
      throwsCode(ErrorCode.agentTemplateReadOnly),
    );
  });

  test('conversations are paged, newest first', () async {
    final chats = app.container.read(chatsRepositoryProvider);
    final first = await chats.sessions(FakeSeed.bearId);
    final second = await chats.sessions(
      FakeSeed.bearId,
      cursor: first.nextCursor,
    );
    final all = [...first.items, ...second.items];
    expect(first.items, hasLength(20));
    expect(second.nextCursor, isEmpty);
    final times = all.map((session) => session.startedAt).toList();
    expect(times, [...times]..sort((a, b) => b.compareTo(a)));

    final messages = await chats.messages(all.first.id);
    expect(messages.items.first.role, ChatRole.user);
    await chats.deleteSession(all.first.id);
    await expectLater(
      chats.messages(all.first.id),
      throwsCode(ErrorCode.chatSessionNotFound),
    );
  });

  test('the profile changes field by field', () async {
    final profile = app.container.read(profileRepositoryProvider);
    await profile.update(avatarUrl: 'https://cdn.test/a.png');
    final renamed = await profile.update(nickname: '新名字');
    expect(renamed.nickname, '新名字');
    expect(renamed.avatarUrl, 'https://cdn.test/a.png');
    expect((await profile.update(avatarUrl: '')).avatarUrl, isNull);
  });
}
