import 'package:flutter/widgets.dart';

import '../../core/i18n/strings.dart';

abstract class ProvisioningStrings {
  const ProvisioningStrings();

  static const all = Strings<ProvisioningStrings>(
    zh: _ProvisioningStringsZh(),
    en: _ProvisioningStringsEn(),
  );

  static ProvisioningStrings of(BuildContext context) => all.of(context);

  String get title;
  String get message;
}

class _ProvisioningStringsZh extends ProvisioningStrings {
  const _ProvisioningStringsZh();

  @override
  String get title => '给玩具连上 Wi-Fi';
  @override
  String get message => '这里会一步步说明：让玩具进入配网模式，连上它的热点，再选择家里的 Wi-Fi。';
}

class _ProvisioningStringsEn extends ProvisioningStrings {
  const _ProvisioningStringsEn();

  @override
  String get title => 'Connect the toy to Wi-Fi';
  @override
  String get message =>
      'Steps will be shown here: put the toy in setup mode, join its hotspot, then choose your home Wi-Fi.';
}
