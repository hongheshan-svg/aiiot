import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/api/api_providers.dart';
import '../../../core/preferences/app_preferences.dart';
import '../../../core/session/session_store.dart';
import '../domain/alarms_repository.dart';
import 'fake_alarms_repository.dart';
import 'http_alarms_repository.dart';

final alarmsRepositoryProvider = Provider<AlarmsRepository>((ref) {
  ref.watch(currentUserIdProvider);
  // The server names things in the language of the request.
  final language = ref.watch(effectiveLocaleProvider).languageCode;
  return selectBackend(
    ref,
    fake: (client) => FakeAlarmsRepository(client, language: language),
    http: HttpAlarmsRepository.new,
  );
});
