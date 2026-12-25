import '../../../../core/api/api.dart';
import '../../../../core/api/http_call.dart';
import '../domain/agents_repository.dart';

class HttpAgentsRepository implements AgentsRepository {
  HttpAgentsRepository(AppApi api) : _agents = api.agents;

  final AgentsClient _agents;

  @override
  Future<PageResult<Agent>> list({
    AgentScope scope = AgentScope.all,
    String? cursor,
  }) => httpCall(() async {
    final page = await _agents.listAgents(scope: scope, cursor: cursor);
    return PageResult(page.items, nextCursor: page.nextCursor);
  });

  @override
  Future<Agent> get(String id) => httpCall(() => _agents.getAgent(agentId: id));

  @override
  Future<Agent> create(AgentCreate agent) {
    final key = newIdempotencyKey();
    return httpCall(
      () => _agents.createAgent(body: agent, idempotencyKey: key),
    );
  }

  @override
  Future<Agent> update(String id, AgentUpdate changes) =>
      httpCall(() => _agents.updateAgent(agentId: id, body: changes));

  @override
  Future<void> delete(String id) =>
      httpCall(() => _agents.deleteAgent(agentId: id));

  @override
  Future<PageResult<Voice>> voices({String? language, String? cursor}) =>
      httpCall(() async {
        final page = await _agents.listVoices(
          language: language,
          cursor: cursor,
        );
        return PageResult(page.items, nextCursor: page.nextCursor);
      });
}
