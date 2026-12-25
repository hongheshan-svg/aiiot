// The page frame and everything that heads a page or a part of one.

import 'package:flutter/services.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../i18n/core_strings.dart';
import '../routing/app_paths.dart';
import '../theme/tokens.dart';
import 'app_icons.dart';
import 'buttons.dart';
import 'content_width.dart';

/// A page: halo backdrop, safe area, an optional [header] above the [body] and
/// an optional [bottom] bar of fixed buttons. There is no Material app bar.
class AppScaffold extends StatelessWidget {
  const AppScaffold({
    required this.body,
    this.header,
    this.bottom,
    this.halo = AppHalo.home,
    super.key,
  });

  /// Fills the space left; scrollable pages pass a scroll view.
  final Widget body;

  /// Usually a [SubPageBar] or a [TabHeader].
  final Widget? header;

  /// Stays above the keyboard. Padded 20 left and right.
  final Widget? bottom;
  final AppHalo halo;

  @override
  Widget build(BuildContext context) {
    final colors = context.colors;
    final icons = colors.isDark ? Brightness.light : Brightness.dark;
    return AnnotatedRegion<SystemUiOverlayStyle>(
      value: SystemUiOverlayStyle(
        statusBarColor: Colors.transparent,
        statusBarIconBrightness: icons,
        statusBarBrightness: colors.brightness,
        systemNavigationBarColor: colors.tabBar,
        systemNavigationBarIconBrightness: icons,
      ),
      child: ColoredBox(
        color: colors.page,
        child: CustomPaint(
          painter: _HaloPainter(
            colors.halos[halo]!,
            MediaQuery.paddingOf(context).top,
          ),
          child: Scaffold(
            backgroundColor: Colors.transparent,
            body: SafeArea(
              child: ContentWidth(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    ?header,
                    Expanded(child: body),
                    if (bottom case final bottom?)
                      Padding(
                        padding: const EdgeInsets.fromLTRB(
                          AppSpacing.page,
                          AppSpacing.xs,
                          AppSpacing.page,
                          AppSpacing.m,
                        ),
                        child: bottom,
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

class _HaloPainter extends CustomPainter {
  const _HaloPainter(this.spots, this.top);

  final List<HaloSpot> spots;
  final double top;

  @override
  void paint(Canvas canvas, Size size) {
    canvas.clipRect(Offset.zero & size);
    for (final spot in spots) {
      final paint = Paint()
        ..shader = RadialGradient(
          colors: [spot.color, spot.color.withValues(alpha: 0)],
        ).createShader(Rect.fromCircle(center: Offset.zero, radius: 1));
      canvas
        ..save()
        ..translate(size.width * spot.x, top + spot.y)
        ..scale(spot.radiusX, spot.radiusY)
        ..drawCircle(Offset.zero, 1, paint)
        ..restore();
    }
  }

  @override
  bool shouldRepaint(_HaloPainter old) => old.spots != spots || old.top != top;
}

/// The navigation bar of a page below the tabs: round back button, centred
/// title, and a "more" button or an empty space of the same width.
class SubPageBar extends StatelessWidget {
  const SubPageBar({
    required this.title,
    this.subtitle,
    this.onBack,
    this.onMore,
    this.trailing,
    super.key,
  });

  final String title;
  final String? subtitle;

  /// By default goes back one page, or home when there is none.
  final VoidCallback? onBack;

  /// Shows the "…" button.
  final VoidCallback? onMore;

  /// Instead of the "…" button.
  final Widget? trailing;

  @override
  Widget build(BuildContext context) {
    final strings = CoreStrings.of(context);
    final text = context.text;
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 15, vertical: 5),
      child: Row(
        children: [
          BackCircleButton(onPressed: onBack),
          Expanded(
            child: Column(
              children: [
                Semantics(
                  header: true,
                  child: Text(
                    title,
                    style: text.navTitle,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                  ),
                ),
                if (subtitle case final subtitle?)
                  Text(
                    subtitle,
                    style: text.tiny,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                  ),
              ],
            ),
          ),
          trailing ??
              (onMore == null
                  ? const SizedBox(width: AppSizes.touch)
                  : RoundIconButton(
                      key: const Key('more'),
                      icon: AppIcons.more,
                      label: strings.more,
                      onPressed: onMore,
                    )),
        ],
      ),
    );
  }
}

class BackCircleButton extends StatelessWidget {
  const BackCircleButton({this.onPressed, super.key});

  final VoidCallback? onPressed;

  @override
  Widget build(BuildContext context) => RoundIconButton(
    key: const Key('back'),
    icon: AppIcons.back,
    label: CoreStrings.of(context).back,
    onPressed:
        onPressed ??
        () async {
          final navigator = Navigator.of(context);
          if (navigator.canPop()) {
            await navigator.maybePop();
          } else {
            context.go(AppPaths.devices);
          }
        },
  );
}

/// The large title of a tab, with an optional line above it and a button to the
/// right.
class TabHeader extends StatelessWidget {
  const TabHeader({
    required this.title,
    this.overline,
    this.trailing,
    this.shrinkTitle = true,
    super.key,
  });

  final String title;
  final String? overline;
  final Widget? trailing;

  /// A title that does not fit is scaled down. Set false for one holding a
  /// person's name, which wraps to a second line and is then cut off.
  final bool shrinkTitle;

  @override
  Widget build(BuildContext context) {
    final text = context.text;
    final heading = Text(
      title,
      style: text.title,
      maxLines: shrinkTitle ? 1 : 3,
      overflow: shrinkTitle ? TextOverflow.visible : TextOverflow.ellipsis,
    );
    return Padding(
      padding: const EdgeInsetsDirectional.fromSTEB(
        AppSpacing.xl,
        AppSpacing.m,
        AppSpacing.l,
        AppSpacing.xs,
      ),
      child: Row(
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                if (overline case final overline?)
                  Text(overline, style: text.body),
                Semantics(
                  header: true,
                  child: shrinkTitle
                      ? FittedBox(
                          fit: BoxFit.scaleDown,
                          alignment: AlignmentDirectional.centerStart,
                          child: heading,
                        )
                      // Large already: scaled on without end it would break
                      // words apart.
                      : MediaQuery.withClampedTextScaling(
                          maxScaleFactor: 1.3,
                          child: heading,
                        ),
                ),
              ],
            ),
          ),
          ?trailing,
        ],
      ),
    );
  }
}

/// The title of a part of a page, with an optional link or note to the right.
/// Brings its own page margin and the space above and below.
class SectionHeader extends StatelessWidget {
  const SectionHeader(
    this.title, {
    this.note,
    this.actionLabel,
    this.onAction,
    super.key,
  });

  final String title;
  final String? note;
  final String? actionLabel;
  final VoidCallback? onAction;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.fromLTRB(
      AppSpacing.page,
      AppSpacing.xxl,
      AppSpacing.page,
      AppSpacing.m,
    ),
    // The link moves to its own line rather than breaking the title apart.
    child: SizedBox(
      width: double.infinity,
      child: Wrap(
        alignment: WrapAlignment.spaceBetween,
        crossAxisAlignment: WrapCrossAlignment.center,
        spacing: AppSpacing.s,
        children: [
          Semantics(
            header: true,
            child: Text(title, style: context.text.section),
          ),
          if (note case final note?) Text(note, style: context.text.body),
          if (actionLabel case final label?)
            TextLink(label: label, onPressed: onAction),
        ],
      ),
    ),
  );
}

/// "Step n of all" above a row of short bars.
class StepBars extends StatelessWidget {
  const StepBars({required this.current, required this.total, super.key});

  /// Starting at 1.
  final int current;
  final int total;

  @override
  Widget build(BuildContext context) {
    final colors = context.colors;
    return Column(
      children: [
        Text(
          CoreStrings.of(context).step(current, total),
          style: context.text.small,
        ),
        const SizedBox(height: AppSpacing.xs),
        ExcludeSemantics(
          child: Row(
            mainAxisAlignment: MainAxisAlignment.center,
            spacing: 6,
            children: [
              for (var step = 1; step <= total; step++)
                Container(
                  width: step == current ? 28 : 14,
                  height: 5,
                  decoration: BoxDecoration(
                    color: step <= current ? colors.accent : colors.switchOff,
                    borderRadius: BorderRadius.circular(AppRadii.bar),
                  ),
                ),
            ],
          ),
        ),
      ],
    );
  }
}
