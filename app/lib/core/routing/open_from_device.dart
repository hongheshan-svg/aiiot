import 'dart:async';

import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';

/// Opens a page from the page of a device. A device behind a gateway was opened
/// on top of the gateway's page: its pages go on top too, so that back returns
/// the way it came.
void openFromDevice(
  BuildContext context,
  String path, {
  required bool behindGateway,
}) => behindGateway ? unawaited(context.push<void>(path)) : context.go(path);
