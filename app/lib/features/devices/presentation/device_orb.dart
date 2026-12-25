import 'package:material_ui/material_ui.dart';

import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_icons.dart';

/// The toy as three concentric discs.
class DeviceOrb extends StatelessWidget {
  const DeviceOrb({required this.awake, super.key});

  /// A toy that cannot be reached is drawn faded.
  final bool awake;

  @override
  Widget build(BuildContext context) {
    final colors = context.colors;
    Widget disc(double size, Widget child, {Color? color, Decoration? fill}) =>
        Container(
          width: size,
          height: size,
          alignment: Alignment.center,
          decoration:
              fill ?? BoxDecoration(shape: BoxShape.circle, color: color),
          child: child,
        );
    return ExcludeSemantics(
      child: Opacity(
        opacity: awake ? 1 : 0.45,
        child: Center(
          child: disc(
            212,
            disc(
              166,
              disc(
                120,
                AppIcon(AppIcons.sparkle, size: 61, color: colors.onTone),
                fill: BoxDecoration(
                  shape: BoxShape.circle,
                  gradient: colors.tone(IconTone.purple),
                  boxShadow: [
                    BoxShadow(
                      color: colors.orbShadow,
                      offset: const Offset(0, 12),
                      blurRadius: 32,
                    ),
                  ],
                ),
              ),
              color: colors.orbMiddle,
            ),
            color: colors.orbOuter,
          ),
        ),
      ),
    );
  }
}
