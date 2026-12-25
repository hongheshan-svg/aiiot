import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../brand/brand_controller.dart';
import '../theme/tokens.dart';
import 'app_icons.dart';

/// The brand's logo, or a generic icon on the logo gradient while there is
/// none. Loads from the network: do not show it before the privacy consent.
class BrandMark extends ConsumerWidget {
  const BrandMark({this.size = 72, super.key});

  final double size;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final brand = ref.watch(brandProvider);
    final colors = context.colors;
    final fallback = Container(
      width: size,
      height: size,
      alignment: Alignment.center,
      decoration: BoxDecoration(gradient: colors.logo),
      child: AppIcon(AppIcons.sparkle, size: size * 0.53, color: colors.onTone),
    );
    final url = brand.logoUrl;
    return Semantics(
      image: true,
      label: brand.name,
      child: ClipRRect(
        borderRadius: BorderRadius.circular(size * 22 / 72),
        child: url == null
            ? fallback
            : Image.network(
                url,
                width: size,
                height: size,
                fit: BoxFit.cover,
                excludeFromSemantics: true,
                errorBuilder: (_, _, _) => fallback,
              ),
      ),
    );
  }
}
