import 'dart:async';
import 'dart:ui' as ui;

import 'package:flutter/foundation.dart';
import 'package:flutter/rendering.dart';
import 'package:material_ui/material_ui.dart';

import '../i18n/core_strings.dart';
import '../theme/tokens.dart';
import '../widgets/app_scaffold.dart';
import '../widgets/buttons.dart';
import '../widgets/message_view.dart';
import 'avatar_strings.dart';

/// Crops a picture to the square around a circle: drag, pinch and rotate. Pops
/// with a PNG of [outputSize] pixels.
class AvatarCropPage extends StatefulWidget {
  const AvatarCropPage(this.bytes, {super.key});

  static const outputSize = 512;

  final Uint8List bytes;

  @override
  State<AvatarCropPage> createState() => _AvatarCropPageState();
}

class _AvatarCropPageState extends State<AvatarCropPage> {
  final _boundary = GlobalKey();
  final _transform = TransformationController();

  Size? _image;
  bool _unreadable = false;
  int _turns = 0;
  bool _busy = false;

  /// The viewport side and turns the current transform was centred for.
  (double, int)? _centred;

  @override
  void initState() {
    super.initState();
    unawaited(_measure());
  }

  @override
  void dispose() {
    _transform.dispose();
    super.dispose();
  }

  Future<void> _measure() async {
    try {
      // Decoded rather than asked of `ImageDescriptor`, which cannot tell the
      // size on web.
      final codec = await ui.instantiateImageCodec(widget.bytes);
      final frame = await codec.getNextFrame();
      final size = Size(
        frame.image.width.toDouble(),
        frame.image.height.toDouble(),
      );
      frame.image.dispose();
      codec.dispose();
      if (mounted) setState(() => _image = size);
    } on Object catch (error) {
      debugPrint('Unreadable picture: ${error.runtimeType}');
      if (mounted) setState(() => _unreadable = true);
    }
  }

  Future<void> _use() async {
    setState(() => _busy = true);
    final boundary =
        _boundary.currentContext!.findRenderObject()! as RenderRepaintBoundary;
    final image = await boundary.toImage(
      pixelRatio: AvatarCropPage.outputSize / boundary.size.width,
    );
    final data = await image.toByteData(format: ui.ImageByteFormat.png);
    image.dispose();
    if (mounted) Navigator.of(context).pop(data?.buffer.asUint8List());
  }

  @override
  Widget build(BuildContext context) {
    final strings = AvatarStrings.of(context);
    final ready = _image != null;
    return AppScaffold(
      header: SubPageBar(title: strings.cropTitle),
      body: _unreadable
          ? MessageView(message: strings.unreadable)
          : !ready
          ? const LoadingView()
          : ListView(
              physics: const NeverScrollableScrollPhysics(),
              padding: const EdgeInsets.all(AppSpacing.page),
              children: [
                Center(
                  child: ConstrainedBox(
                    constraints: const BoxConstraints(maxWidth: 360),
                    child: AspectRatio(
                      aspectRatio: 1,
                      child: LayoutBuilder(
                        builder: (context, constraints) =>
                            _viewport(context, constraints.maxWidth),
                      ),
                    ),
                  ),
                ),
                const SizedBox(height: AppSpacing.m),
                Text(
                  strings.cropHelp,
                  style: context.text.small,
                  textAlign: TextAlign.center,
                ),
                Center(
                  child: TextLink(
                    label: strings.rotate,
                    onPressed: () => setState(() => _turns = (_turns + 1) % 4),
                  ),
                ),
              ],
            ),
      bottom: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          AppButton(
            label: strings.use,
            busy: _busy,
            onPressed: ready ? () => unawaited(_use()) : null,
          ),
          AppButton(
            label: CoreStrings.of(context).cancel,
            kind: AppButtonKind.quiet,
            onPressed: () => Navigator.of(context).pop(),
          ),
        ],
      ),
    );
  }

  Widget _viewport(BuildContext context, double side) {
    final image = _turns.isOdd ? _image!.flipped : _image!;
    // The shorter side fills the square.
    final scale = side / image.shortestSide;
    final size = image * scale;
    if (_centred != (side, _turns)) {
      _centred = (side, _turns);
      _transform.value = Matrix4.translationValues(
        (side - size.width) / 2,
        (side - size.height) / 2,
        0,
      );
    }
    return Stack(
      fit: StackFit.expand,
      children: [
        RepaintBoundary(
          key: _boundary,
          child: ClipRect(
            child: ColoredBox(
              color: context.colors.surface,
              child: InteractiveViewer(
                transformationController: _transform,
                constrained: false,
                minScale: 1,
                maxScale: 5,
                child: SizedBox(
                  width: size.width,
                  height: size.height,
                  child: RotatedBox(
                    quarterTurns: _turns,
                    child: Image.memory(widget.bytes, fit: BoxFit.fill),
                  ),
                ),
              ),
            ),
          ),
        ),
        IgnorePointer(
          child: CustomPaint(painter: _CircleMask(context.colors.mask)),
        ),
      ],
    );
  }
}

/// Dims everything outside the circle.
class _CircleMask extends CustomPainter {
  const _CircleMask(this.color);

  final Color color;

  @override
  void paint(Canvas canvas, Size size) {
    final bounds = Offset.zero & size;
    canvas.drawPath(
      Path()
        ..fillType = PathFillType.evenOdd
        ..addRect(bounds)
        ..addOval(bounds),
      Paint()..color = color,
    );
  }

  @override
  bool shouldRepaint(_CircleMask old) => old.color != color;
}
