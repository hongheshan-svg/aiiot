// The one place that chooses the push service of a build.
//
// There is no real service until there are accounts with them and the final
// package name; then a real `PushGateway` is returned here, per platform and
// brand. See docs/app-design.md, "告警推送". The fake one must never be used by
// a released app against a real server: it would register made-up tokens.

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/misc.dart';

import '../core/config/app_config.dart';
import '../core/push/push_gateway.dart';

/// Set for the automatic flows against a test server (tool/phone.sh). Has no
/// effect in a release build.
const _fakeRequested = bool.fromEnvironment('AIIOT_FAKE_PUSH');

PushGateway buildPushGateway(
  AppConfig config, {
  bool requested = _fakeRequested,
  bool release = kReleaseMode,
}) => config.isFake || (requested && !release)
    ? FakePushGateway()
    : const UnavailablePushGateway();

Override pushOverride() => pushGatewayProvider.overrideWith(
  (ref) => buildPushGateway(ref.watch(appConfigProvider)),
);
