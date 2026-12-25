import '../../../../core/api/api.dart';

/// Characters and their voices. Every method throws [ApiException].
abstract interface class AgentsRepository {
  /// Own agents first, then templates, unless [scope] picks one kind.
  Future<PageResult<Agent>> list({AgentScope scope, String? cursor});

  Future<Agent> get(String id);

  Future<Agent> create(AgentCreate agent);

  /// Fields left null stay as they are. Templates are read-only.
  Future<Agent> update(String id, AgentUpdate changes);

  Future<void> delete(String id);

  Future<PageResult<Voice>> voices({String? language, String? cursor});
}
