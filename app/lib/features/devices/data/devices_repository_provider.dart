import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/api/api_providers.dart';
import '../../../core/session/session_store.dart';
import '../domain/devices_repository.dart';
import 'fake_devices_repository.dart';
import 'http_devices_repository.dart';

final devicesRepositoryProvider = Provider<DevicesRepository>((ref) {
  // Another user must not see what was loaded for this one.
  ref.watch(currentUserIdProvider);
  return selectBackend(
    ref,
    fake: FakeDevicesRepository.new,
    http: HttpDevicesRepository.new,
  );
});
