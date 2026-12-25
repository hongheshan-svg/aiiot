import 'package:dio/dio.dart' show MultipartFile;

import '../../../../core/api/api.dart';
import '../../../../core/api/http_call.dart';
import '../../../../core/recorder/recording.dart';
import '../domain/voices_repository.dart';

class HttpVoicesRepository implements VoicesRepository {
  HttpVoicesRepository(AppApi api) : _voices = api.agents;

  final AgentsClient _voices;

  @override
  Future<PageResult<Voice>> mine({String? cursor}) => httpCall(() async {
    final page = await _voices.listVoices(
      kind: VoiceKind.cloned,
      cursor: cursor,
    );
    return PageResult(page.items, nextCursor: page.nextCursor);
  });

  @override
  Future<Voice> get(String id) => httpCall(() => _voices.getVoice(voiceId: id));

  @override
  Future<Voice> clone({
    required Recording recording,
    required String name,
    required String language,
    required bool consent,
  }) {
    final key = newIdempotencyKey();
    return httpCall(
      () => _voices.cloneVoice(
        idempotencyKey: key,
        audio: MultipartFile.fromBytes(
          recording.wav,
          filename: 'recording.wav',
        ),
        name: name,
        language: language,
        consent: consent,
      ),
    );
  }

  @override
  Future<void> delete(String id) =>
      httpCall(() => _voices.deleteVoice(voiceId: id));
}
