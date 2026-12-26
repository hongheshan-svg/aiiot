/// The contract between the framework and what it shows for one kind of
/// product.
///
/// The shell, the shared pages and the routing know this file only; they never
/// name a kind of product (`test/architecture_test.dart` enforces it). A module
/// is chosen by `display.module` of a device; a name no module claims gets the
/// generic one, which draws everything from what the server sends.
library;

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../api/api.dart';
import '../routing/feature_routes.dart';
import '../theme/tokens.dart';
import '../widgets/app_icons.dart';
import 'device_strings.dart';

/// How much of the home page's width a card takes.
enum HomeCardSpan { half, full }

/// What the device page hands to a module.
class DevicePageData {
  const DevicePageData({
    required this.device,
    required this.shadow,
    required this.shadowFailed,
    required this.awake,
    required this.strings,
    required this.row,
  });

  final DeviceDetail device;

  /// Null while loading or when it could not be read.
  final DeviceShadow? shadow;
  final bool shadowFailed;

  /// Online and usable.
  final bool awake;

  /// The words of this product.
  final DeviceStrings strings;

  /// The row of a property: its value, the control when it can be written, and
  /// what became of the last change. Confirmation is taken care of.
  final Widget Function(ThingProperty property) row;

  ThingProperty? property(String id) =>
      device.properties.where((property) => property.id == id).firstOrNull;
}

/// One page of a module's way to add a device, shown before the code is asked
/// for.
class BindingStep {
  const BindingStep({
    required this.actionKey,
    required this.actionLabel,
    required this.body,
  });

  final Key actionKey;
  final String Function(BuildContext context) actionLabel;
  final List<Widget> Function(BuildContext context, WidgetRef ref) body;
}

/// The texts of adding a device that differ per product.
class BindingWords {
  const BindingWords({
    required this.addTitle,
    required this.codeTitle,
    required this.codeHelp,
    required this.codeLabel,
    required this.nameLabel,
    required this.codeShort,
    required this.codeInvalid,
    required this.codeExpired,
    required this.alreadyBound,
    required this.boundTitle,
    required this.boundMessage,
    required this.leaveMessage,
    this.devHint,
  });

  final String addTitle;
  final String codeTitle;
  final String codeHelp;
  final String codeLabel;
  final String nameLabel;
  final String codeShort;
  final String codeInvalid;
  final String codeExpired;
  final String alreadyBound;
  final String Function(String name) boundTitle;
  final String boundMessage;
  final String leaveMessage;

  /// What the fake backend accepts, shown in development builds.
  final String? devHint;
}

/// A module's own way of adding one of its devices, for hardware that needs
/// preparing before it shows a code. Its code is six digits.
class BindingGuide {
  const BindingGuide({
    required this.icon,
    required this.title,
    required this.subtitle,
    required this.skipLabel,
    required this.words,
    required this.steps,
  });

  final AppIcons icon;

  /// Names the entry on the page that asks for a code.
  final String Function(BuildContext context) title;
  final String Function(BuildContext context) subtitle;

  /// On the first step, for a device that shows its code already.
  final String Function(BuildContext context) skipLabel;
  final BindingWords Function(BuildContext context) words;
  final List<BindingStep> steps;
}

/// What one kind of product supplies. Its routes are those of [FeatureRoutes].
///
/// A module's widgets are built inside guards, so that one that fails leaves
/// the rest of the page.
abstract class ProductModule extends FeatureRoutes {
  const ProductModule();

  /// The values of `display.module` it draws.
  Set<String> get names;

  /// Used when the server names an icon the app does not have.
  AppIcons get icon;

  /// Of its icons when the product has no accent colour.
  IconTone get tone;

  /// Whether its devices can raise alarms; decides whether alarms are offered.
  bool get raisesAlarms;

  HomeCardSpan get span;

  /// The words of the device pages, with [ProductDisplay.words] filled in.
  DeviceStrings strings(Locale locale, ProductDisplay display);

  Widget homeCard(BuildContext context, Device device, VoidCallback onTap);

  /// The card among devices of other modules, where every card is a row of the
  /// whole width. A module whose [homeCard] is one already keeps this.
  Widget homeRow(BuildContext context, Device device, VoidCallback onTap) =>
      homeCard(context, device, onTap);

  /// Added after the status in the title bar of the device page.
  String? statusDetail(BuildContext context, DevicePageData page);

  /// The glow behind the device page.
  AppHalo halo({required bool awake});

  /// The top of the device page.
  Widget deviceHeader(BuildContext context, DevicePageData page);

  /// The rest of the device page.
  Widget deviceBody(BuildContext context, DevicePageData page);

  /// Reloads what the module shows on the page of [deviceId] besides the
  /// device and its values.
  Future<void> refreshDevice(WidgetRef ref, String deviceId) async {}

  /// Rows for the account page. [owned] says whether the user has a device of
  /// this module; without one, only what is needed to remove stored data.
  List<Widget> accountRows(
    BuildContext context,
    WidgetRef ref, {
    required bool owned,
  }) => const [];

  /// Reloads what [accountRows] shows.
  void refreshAccount(WidgetRef ref) {}

  /// What deleting the account removes besides devices and records.
  List<String> deletionNotes(BuildContext context, WidgetRef ref) => const [];

  /// What removing [device] from the account deletes besides its records.
  List<String> unbindNotes(
    BuildContext context,
    WidgetRef ref,
    DeviceDetail device,
  ) => const [];

  BindingGuide? get bindingGuide => null;
}
