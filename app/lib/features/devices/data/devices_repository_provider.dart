import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/api/api_providers.dart';
import '../../../core/preferences/app_preferences.dart';
import '../../../core/session/session_store.dart';
import '../domain/devices_repository.dart';
import 'fake_devices_repository.dart';
import 'http_devices_repository.dart';

final devicesRepositoryProvider = Provider<DevicesRepository>((ref) {
  // Another user must not see what was loaded for this one.
  ref.watch(currentUserIdProvider);
  // The server names things in the language of the request: another one
  // reloads them.
  final language = ref.watch(effectiveLocaleProvider).languageCode;
  return selectBackend(
    ref,
    fake: (client) => FakeDevicesRepository(client, language: language),
    http: HttpDevicesRepository.new,
  );
});
