import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../brand/brand_controller.dart';
import 'toy_avatar.dart';

/// The brand's logo, or a friendly face while there is none.
class BrandLogo extends ConsumerWidget {
  const BrandLogo({this.size = 96, super.key});

  final double size;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final brand = ref.watch(brandProvider);
    final fallback = ToyAvatar(seed: 'c', awake: true, size: size);
    final url = brand.logoUrl;
    if (url == null) return fallback;
    return ClipRRect(
      borderRadius: BorderRadius.circular(size / 4),
      child: Image.network(
        url,
        width: size,
        height: size,
        fit: BoxFit.cover,
        semanticLabel: brand.name,
        errorBuilder: (_, _, _) => fallback,
      ),
    );
  }
}
