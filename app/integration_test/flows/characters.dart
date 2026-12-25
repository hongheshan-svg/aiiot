// Characters: creating, giving to a toy, editing, deleting.

import 'package:aiiot_app/core/api/api.dart';
import 'package:aiiot_app/core/routing/app_paths.dart';
import 'package:aiiot_app/features/devices/data/devices_repository_provider.dart';
import 'package:aiiot_app/modules/toy/agents/agents_strings.dart';
import 'package:aiiot_app/modules/toy/agents/data/agents_repository_provider.dart';
import 'package:flutter_test/flutter_test.dart';

import '../support/robot.dart';
import 'toys.dart';

Future<void> characters(Robot r, Toys toys) async {
  Future<List<Agent>> mine() async =>
      (await r.app.read(agentsRepositoryProvider).list(scope: AgentScope.mine))
          .items;
  Future<String?> agentOfToy() async =>
      (await r.app.read(devicesRepositoryProvider).get(toys.open)).agent?.id;

  await r.flow('characters: create, assign, edit, delete', () async {
    await openToy(r, toys.open);
    final former = await agentOfToy();
    await r.tapKey('detail.character');
    await r.see(byKey('agents.create'), what: 'the list of characters');
    await r.shot('characters');

    await r.tapKey('agents.create');
    await r.see(byKey('agent.name'));
    await r.shot('character-new');
    await r.type('agent.name', '故事熊');
    await r.type('agent.persona', '你是一只爱讲故事的熊。');
    await r.shot('character-form-keyboard');
    r.expectVisible(byKey('agent.save'), 'the save button');
    await r.closeKeyboard();
    final strings = AgentsStrings.of(r.context);
    await r.reveal(byKey('agent.language'));
    expect(find.text(strings.followsToy), findsOneWidget);
    await r.tapKey('agent.language');
    await r.see(byKey('language.follow'));
    await r.shot('character-language');
    await r.tapKey('language.en-US');
    await r.tapKey('agent.language');
    await r.tapKey('language.follow');
    await r.tapKey('agent.save');
    final created = await r.until(
      'the new character',
      () async => (await mine()).firstOrNull,
    );
    expect(created.language, isEmpty);
    await r.see(byKey('agents.create'), what: 'the list again');

    await r.tapKey(created.id);
    await r.until(
      'the toy to have the character',
      () async => await agentOfToy() == created.id,
    );
    await r.shot('characters-chosen');
    await r.back();
    await r.at(AppPaths.device(toys.open));
    await r.see(find.textContaining('故事熊'));

    await r.tapKey('detail.character');
    await r.tapKey('agent.edit.${created.id}');
    await r.see(byKey('agent.name'));
    await r.type('agent.greeting', '你好呀！');
    await r.closeKeyboard();
    await r.shot('character-edit');
    await r.tapKey('agent.save');
    await r.until(
      'the greeting on the server',
      () async =>
          (await r.app.read(agentsRepositoryProvider).get(created.id))
              .greeting ==
          '你好呀！',
    );
    await r.see(byKey('agents.create'), what: 'the list again');

    await r.tapKey('agent.edit.${created.id}');
    await r.tapKey('agent.delete');
    await r.see(byKey('dialog.confirm'));
    await r.tapKey('dialog.confirm');
    await r.until(
      'the character to be gone',
      () async => (await mine()).isEmpty,
    );
    await r.see(byKey('agents.create'), what: 'the list again');
    await r.gone(byKey(created.id));
    expect(await agentOfToy(), isNot(created.id));
    await r.back();
    await r.at(AppPaths.device(toys.open));
    expect(find.textContaining('故事熊'), findsNothing);
    expect(former, isNotNull);
  });
}
