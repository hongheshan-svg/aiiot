import '../../../../core/api/api.dart';
import '../../../../core/fake/fake_backend.dart';
import '../../../../core/fake/fake_client.dart';
import '../../../../core/fake/fake_seed.dart';
import '../domain/agents_repository.dart';

class FakeAgentsRepository implements AgentsRepository {
  const FakeAgentsRepository(this._client);

  final FakeClient _client;

  /// Texts containing this word are refused, to show the moderation error.
  static const rejectedWord = FakeBackend.rejectedWord;

  static const _maxOwnAgents = 10;

  @override
  Future<PageResult<Agent>> list({
    AgentScope scope = AgentScope.all,
    String? cursor,
  }) => _client.call(
    (backend, account) => backend.page([
      if (scope != AgentScope.template) ...account.agents,
      if (scope != AgentScope.mine) ...backend.templates,
    ], cursor: cursor),
  );

  @override
  Future<Agent> get(String id) =>
      _client.call((backend, account) => backend.agent(account, id));

  @override
  Future<Agent> create(AgentCreate agent) => _client.call((backend, account) {
    _requireCustomAgents(backend);
    if (account.agents.length >= _maxOwnAgents) {
      throw ApiException.known(ErrorCode.agentLimitReached, 409);
    }
    _moderate([
      agent.name,
      agent.description,
      agent.personaPrompt,
      agent.greeting,
    ]);
    final now = backend.now().toUtc();
    final created = Agent(
      id: backend.newId(),
      name: agent.name,
      avatarUrl: _emptyToNull(agent.avatarUrl),
      description: agent.description ?? '',
      personaPrompt: agent.personaPrompt,
      greeting: agent.greeting ?? '',
      language: agent.language ?? '',
      voiceId: _voice(backend, account, agent.voiceId),
      memoryEnabled: agent.memoryEnabled ?? true,
      isTemplate: false,
      createdAt: now,
      updatedAt: now,
    );
    account.agents.insert(0, created);
    return created;
  });

  @override
  Future<Agent> update(String id, AgentUpdate changes) =>
      _client.call((backend, account) {
        _requireCustomAgents(backend);
        final agent = _own(backend, account, id);
        _moderate([
          changes.name,
          changes.description,
          changes.personaPrompt,
          changes.greeting,
        ]);
        final updated = agent.copyWith(
          name: changes.name ?? agent.name,
          avatarUrl: changes.avatarUrl == null
              ? agent.avatarUrl
              : _emptyToNull(changes.avatarUrl),
          description: changes.description ?? agent.description,
          personaPrompt: changes.personaPrompt ?? agent.personaPrompt,
          greeting: changes.greeting ?? agent.greeting,
          language: changes.language ?? agent.language,
          voiceId: changes.voiceId == null
              ? agent.voiceId
              : _voice(backend, account, changes.voiceId),
          memoryEnabled: changes.memoryEnabled ?? agent.memoryEnabled,
          updatedAt: backend.now().toUtc(),
        );
        account.agents[account.agents.indexOf(agent)] = updated;
        _replaceOnDevices(account, id, FakeSeed.summaryOf(updated));
        return updated;
      });

  @override
  Future<void> delete(String id) => _client.call((backend, account) {
    account.agents.remove(_own(backend, account, id));
    _replaceOnDevices(account, id, FakeSeed.summaryOf(backend.templates.first));
  });

  @override
  Future<PageResult<Voice>> voices({String? language, String? cursor}) =>
      _client.call(
        (backend, account) => backend.page([
          for (final voice in backend.allVoices(account))
            if (language == null || voice.language == language) voice,
        ], cursor: cursor),
      );

  static void _requireCustomAgents(FakeBackend backend) {
    if (!backend.customAgents) {
      throw ApiException.known(ErrorCode.agentCustomizationDisabled, 403);
    }
  }

  static Agent _own(FakeBackend backend, FakeAccount account, String id) {
    final agent = backend.agent(account, id);
    if (agent.isTemplate) {
      throw ApiException.known(ErrorCode.agentTemplateReadOnly, 403);
    }
    return agent;
  }

  static void _replaceOnDevices(
    FakeAccount account,
    String agentId,
    AgentSummary agent,
  ) {
    for (final device in account.devices) {
      if (device.detail.agent?.id == agentId) {
        device.detail = device.detail.copyWith(agent: agent);
      }
    }
  }

  static void _moderate(List<String?> texts) {
    if (texts.any((text) => text?.contains(rejectedWord) ?? false)) {
      throw ApiException.known(ErrorCode.agentContentRejected, 422);
    }
  }

  static String? _voice(FakeBackend backend, FakeAccount account, String? id) {
    if (id == null || id.isEmpty) return null;
    final usable = backend
        .allVoices(account)
        .any(
          (voice) =>
              voice.id == id &&
              voice.status == VoiceStatus.ready &&
              (backend.voiceClone || voice.kind == VoiceKind.preset),
        );
    if (!usable) {
      throw ApiException.known(ErrorCode.agentVoiceUnavailable, 422);
    }
    return id;
  }

  static String? _emptyToNull(String? text) =>
      text == null || text.isEmpty ? null : text;
}
