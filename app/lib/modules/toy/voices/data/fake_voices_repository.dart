import '../../../../core/api/api.dart';
import '../../../../core/fake/fake_client.dart';
import '../../../../core/recorder/recording.dart';
import '../domain/voices_repository.dart';

class FakeVoicesRepository implements VoicesRepository {
  const FakeVoicesRepository(this._client);

  final FakeClient _client;

  @override
  Future<PageResult<Voice>> mine({String? cursor}) => _client.call(
    (backend, account) =>
        backend.page(backend.clonedVoices(account), cursor: cursor),
  );

  @override
  Future<Voice> get(String id) =>
      _client.call((backend, account) => backend.voice(account, id));

  @override
  Future<Voice> clone({
    required Recording recording,
    required String name,
    required String language,
    required bool consent,
  }) => _client.call(
    (backend, account) => backend.cloneVoice(
      account,
      wav: recording.wav,
      name: name,
      language: language,
      consent: consent,
    ),
  );

  @override
  Future<void> delete(String id) =>
      _client.call((backend, account) => backend.deleteVoice(account, id));
}
