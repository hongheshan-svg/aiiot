import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/push/push_gateway.dart';
import '../../../core/widgets/overlays.dart';
import '../data/push_providers.dart';
import '../data/push_registrar.dart';
import '../push_strings.dart';

/// Explains, then lets the system ask. Only ever called in context: the user
/// switching pushes on, or the first device that can raise alarms.
Future<void> askForPushes(BuildContext context, WidgetRef ref) async {
  final strings = PushStrings.of(context);
  final permission = ref.read(pushPermissionProvider.notifier);
  final registrar = ref.read(pushRegistrarProvider);
  final agreed = await showConfirmDialog(
    context,
    title: strings.allowTitle,
    message: strings.allowMessage,
    confirmLabel: strings.allow,
    cancelLabel: strings.notNow,
  );
  if (!agreed) return;
  if (await permission.request() == PushPermission.granted) {
    await registrar.sync();
  }
}
