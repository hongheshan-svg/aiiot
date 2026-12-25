import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../theme/tokens.dart';
import '../widgets/app_icons.dart';
import '../widgets/overlays.dart';
import 'clip_player.dart';

/// The round 32 button playing one clip of [clipPlayerProvider]: play, a spinner
/// while loading, and stop inside a progress ring while playing.
class ClipPlayButton extends ConsumerWidget {
  const ClipPlayButton({
    required this.id,
    required this.source,
    required this.playLabel,
    required this.stopLabel,
    required this.failureMessage,
    super.key,
  });

  final String id;
  final Uri source;

  /// Accessible names.
  final String playLabel;
  final String stopLabel;

  /// Shown when the clip cannot be played.
  final String failureMessage;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final colors = context.colors;
    final state = ref.watch(clipPlayerProvider);
    final status = state.id == id ? state.status : ClipStatus.idle;
    final label = status == ClipStatus.idle ? playLabel : stopLabel;

    Future<void> toggle() async {
      final overlay = Overlay.of(context, rootOverlay: true);
      final played = await ref
          .read(clipPlayerProvider.notifier)
          .toggle(id, source);
      if (!played) showMessageOn(overlay, failureMessage);
    }

    return Semantics(
      button: true,
      label: label,
      excludeSemantics: true,
      onTap: () => unawaited(toggle()),
      child: Tooltip(
        message: label,
        child: InkResponse(
          onTap: () => unawaited(toggle()),
          radius: AppSizes.touch / 2,
          child: SizedBox.square(
            dimension: AppSizes.touch,
            child: Center(
              child: SizedBox.square(
                dimension: 32,
                child: Stack(
                  alignment: Alignment.center,
                  children: [
                    DecoratedBox(
                      decoration: BoxDecoration(
                        shape: BoxShape.circle,
                        color: colors.primaryTint,
                      ),
                      child: const SizedBox.expand(),
                    ),
                    if (status != ClipStatus.idle)
                      SizedBox.expand(
                        child: CircularProgressIndicator(
                          strokeWidth: 2.4,
                          value: status == ClipStatus.loading
                              ? null
                              : state.progress,
                        ),
                      ),
                    if (status == ClipStatus.idle)
                      AppIcon(
                        AppIcons.play,
                        size: 16,
                        color: colors.primaryText,
                      )
                    else if (status == ClipStatus.playing)
                      // The icon set has no "stop"; it is just a square.
                      Container(
                        width: 10,
                        height: 10,
                        decoration: BoxDecoration(
                          color: colors.primaryText,
                          borderRadius: BorderRadius.circular(2),
                        ),
                      ),
                  ],
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
