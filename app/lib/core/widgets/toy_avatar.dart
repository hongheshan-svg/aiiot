import 'package:material_ui/material_ui.dart';

/// The face standing for a toy: eyes open when online, asleep when not.
///
/// Ears and colours follow from [seed], so a device always looks the same and
/// two devices usually differ. Decorative; state it in text next to it.
class ToyAvatar extends StatelessWidget {
  const ToyAvatar({
    required this.seed,
    required this.awake,
    this.size = 72,
    super.key,
  });

  final String seed;
  final bool awake;
  final double size;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    // String.hashCode is not stable between platforms.
    final number = seed.codeUnits.fold(7, (sum, unit) => sum + unit);
    final (fur, ink) = !awake
        ? (colors.surfaceContainerHighest, colors.onSurfaceVariant)
        : switch (number % 3) {
            0 => (colors.primaryFixedDim, colors.onPrimaryFixed),
            1 => (colors.tertiaryContainer, colors.onTertiaryContainer),
            _ => (colors.secondaryContainer, colors.onSecondaryContainer),
          };
    return ExcludeSemantics(
      child: CustomPaint(
        size: Size.square(size),
        painter: _FacePainter(
          fur: fur,
          ink: ink,
          blush: colors.tertiary.withValues(alpha: awake ? 0.45 : 0),
          ears: _Ears.values[number % _Ears.values.length],
          awake: awake,
        ),
      ),
    );
  }
}

enum _Ears { round, long, pointed }

class _FacePainter extends CustomPainter {
  const _FacePainter({
    required this.fur,
    required this.ink,
    required this.blush,
    required this.ears,
    required this.awake,
  });

  final Color fur;
  final Color ink;
  final Color blush;
  final _Ears ears;
  final bool awake;

  @override
  void paint(Canvas canvas, Size size) {
    // Drawn on a 100 by 100 grid.
    canvas.scale(size.width / 100);
    final fill = Paint()..color = fur;
    final inner = Paint()..color = Color.alphaBlend(ink.withAlpha(36), fur);

    for (final side in [-1.0, 1.0]) {
      final x = 50 + side * 27;
      switch (ears) {
        case _Ears.round:
          canvas
            ..drawCircle(Offset(x, 27), 16, fill)
            ..drawCircle(Offset(x, 27), 8, inner);
        case _Ears.long:
          final center = Offset(50 + side * 17, 24);
          canvas
            ..save()
            ..translate(center.dx, center.dy)
            // Sleeping ears flop to the side.
            ..rotate(side * (awake ? 0.12 : 0.55))
            ..drawOval(const Rect.fromLTRB(-10, -24, 10, 24), fill)
            ..drawOval(const Rect.fromLTRB(-4.5, -16, 4.5, 14), inner)
            ..restore();
        case _Ears.pointed:
          canvas.drawPath(
            Path()
              ..moveTo(50 + side * 40, 46)
              ..lineTo(50 + side * 34, 12)
              ..lineTo(50 + side * 8, 30)
              ..close(),
            fill,
          );
      }
    }
    canvas.drawRRect(
      RRect.fromRectAndRadius(
        const Rect.fromLTRB(10, 24, 90, 94),
        const Radius.circular(35),
      ),
      fill,
    );

    final line = Paint()
      ..color = ink
      ..style = PaintingStyle.stroke
      ..strokeWidth = 3.6
      ..strokeCap = StrokeCap.round;
    for (final x in [33.0, 67.0]) {
      if (awake) {
        canvas
          ..drawCircle(Offset(x, 56), 5, Paint()..color = ink)
          ..drawCircle(Offset(x + 1.6, 54.4), 1.6, Paint()..color = fur);
      } else {
        canvas.drawArc(
          Rect.fromCenter(center: Offset(x, 55), width: 13, height: 9),
          0,
          3.1416,
          false,
          line,
        );
      }
      canvas.drawCircle(
        Offset(x < 50 ? 25 : 75, 68),
        5.5,
        Paint()..color = blush,
      );
    }
    canvas.drawArc(
      Rect.fromCenter(
        center: const Offset(50, 66),
        width: awake ? 15 : 8,
        height: awake ? 13 : 5,
      ),
      0,
      3.1416,
      false,
      line,
    );
  }

  @override
  bool shouldRepaint(_FacePainter old) =>
      old.fur != fur ||
      old.ink != ink ||
      old.blush != blush ||
      old.ears != ears ||
      old.awake != awake;
}
