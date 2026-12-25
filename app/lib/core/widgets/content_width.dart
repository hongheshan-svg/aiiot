import 'package:material_ui/material_ui.dart';

/// Centres phone-sized content on tablets and in the browser preview.
class ContentWidth extends StatelessWidget {
  const ContentWidth({required this.child, this.maxWidth = 560, super.key});

  final Widget child;
  final double maxWidth;

  @override
  Widget build(BuildContext context) => Align(
    alignment: Alignment.topCenter,
    child: ConstrainedBox(
      constraints: BoxConstraints(maxWidth: maxWidth),
      child: child,
    ),
  );
}
