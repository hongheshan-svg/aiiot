// Adding a toy: turn it on, connect it to Wi-Fi through its hotspot, then type
// the six digits it reads out.

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/fake/fake_backend.dart';
import '../../core/fake/fake_seed.dart';
import '../../core/modules/product_module.dart';
import '../../core/theme/tokens.dart';
import '../../core/widgets/app_icons.dart';
import '../../core/widgets/cards.dart';
import '../../features/devices/devices_strings.dart';
import 'toy_config.dart';
import 'toy_strings.dart';

final toyBindingGuide = BindingGuide(
  icon: AppIcons.sparkle,
  title: (context) => ToyStrings.of(context).guideEntry,
  subtitle: (context) => ToyStrings.of(context).guideEntryHelp,
  skipLabel: (context) => ToyStrings.of(context).alreadyOnline,
  words: (context) {
    final strings = ToyStrings.of(context);
    return BindingWords(
      addTitle: strings.addTitle,
      codeTitle: strings.bindTitle,
      codeHelp: strings.bindHelp,
      codeLabel: strings.activationCode,
      nameLabel: strings.nameLabel,
      codeShort: strings.codeShort,
      codeInvalid: strings.codeInvalid,
      codeExpired: strings.codeExpired,
      alreadyBound: strings.alreadyBound,
      boundTitle: strings.boundTitle,
      boundMessage: strings.boundMessage,
      leaveMessage: strings.leaveMessage,
      devHint: strings.bindDevHint(
        '${FakeSeed.rabbitCode}, ${FakeSeed.whaleCode}',
        FakeBackend.expiredActivationCode,
        FakeBackend.boundActivationCode,
      ),
    );
  },
  steps: [
    BindingStep(
      actionKey: const Key('bind.next'),
      actionLabel: (context) => DevicesStrings.of(context).next,
      body: _turnOn,
    ),
    BindingStep(
      actionKey: const Key('bind.toCode'),
      actionLabel: (context) => DevicesStrings.of(context).toCode,
      body: _wifi,
    ),
  ],
);

List<Widget> _turnOn(BuildContext context, WidgetRef ref) {
  final strings = ToyStrings.of(context);
  return [
    const Center(
      child: IconCircle(AppIcons.sparkle, tone: IconTone.purple, size: 96),
    ),
    const SizedBox(height: AppSpacing.xl),
    _Heading(strings.turnOnTitle, strings.turnOnHelp),
    const SizedBox(height: AppSpacing.xxl),
    GroupCard(
      children: [
        ListRow(
          icon: AppIcons.power,
          tone: IconTone.purple,
          title: strings.newToy,
          subtitle: strings.newToyHelp,
        ),
        ListRow(
          icon: AppIcons.volume,
          title: strings.usedToy,
          subtitle: strings.usedToyHelp,
        ),
      ],
    ),
  ];
}

List<Widget> _wifi(BuildContext context, WidgetRef ref) {
  final strings = ToyStrings.of(context);
  final config = ref.watch(toyConfigProvider);
  return [
    _Heading(strings.guideTitle, strings.guideHelp),
    const SizedBox(height: AppSpacing.xl),
    AppCard(
      child: NumberedList(
        strings.guideSteps(config.hotspotPrefix, config.portalAddress),
      ),
    ),
    Padding(
      padding: const EdgeInsets.fromLTRB(
        AppSpacing.note,
        AppSpacing.m,
        AppSpacing.note,
        0,
      ),
      child: Text(strings.guideNote, style: context.text.small),
    ),
  ];
}

/// The centred heading of a step.
class _Heading extends StatelessWidget {
  const _Heading(this.title, this.help);

  final String title;
  final String help;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.symmetric(horizontal: AppSpacing.note),
    child: Column(
      children: [
        Semantics(
          header: true,
          child: Text(
            title,
            style: context.text.section,
            textAlign: TextAlign.center,
          ),
        ),
        const SizedBox(height: AppSpacing.xs),
        Text(help, style: context.text.regular, textAlign: TextAlign.center),
      ],
    ),
  );
}
