// The one place that chooses the push service of a build.
//
// Every build uses the fake one until there are accounts with the services and
// the final package name; then a real `PushGateway` is returned here, per
// platform and brand. See docs/app-design.md, "告警推送".

import 'package:flutter_riverpod/misc.dart';

import '../core/push/push_gateway.dart';

PushGateway buildPushGateway() => FakePushGateway();

Override pushOverride() =>
    pushGatewayProvider.overrideWith((ref) => buildPushGateway());
