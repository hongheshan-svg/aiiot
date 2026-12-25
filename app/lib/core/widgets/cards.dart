// Cards, list rows and the round icons in them.

import 'package:material_ui/material_ui.dart';

import '../theme/tokens.dart';
import 'app_icons.dart';
import 'buttons.dart';

/// A coloured circle with a white icon.
class IconCircle extends StatelessWidget {
  const IconCircle(
    this.icon, {
    this.tone = IconTone.blue,
    this.size = AppSizes.rowCircle,
    super.key,
  });

  final AppIcons icon;
  final IconTone tone;
  final double size;

  @override
  Widget build(BuildContext context) => Container(
    width: size,
    height: size,
    alignment: Alignment.center,
    decoration: BoxDecoration(
      shape: BoxShape.circle,
      gradient: context.colors.tone(tone),
    ),
    child: AppIcon(
      icon,
      size: size * (size > 34 ? 0.53 : 0.56),
      color: context.colors.onTone,
    ),
  );
}

/// A person or character: the picture at [url], else the first letter of
/// [name] on a blue gradient, else the user icon.
class UserAvatar extends StatelessWidget {
  const UserAvatar({this.url, this.name, this.size = 60, super.key});

  final String? url;
  final String? name;
  final double size;

  @override
  Widget build(BuildContext context) {
    final colors = context.colors;
    final initial = name?.trim().characters.firstOrNull;
    final fallback = Container(
      width: size,
      height: size,
      alignment: Alignment.center,
      decoration: BoxDecoration(
        shape: BoxShape.circle,
        gradient: colors.avatar,
      ),
      child: initial == null
          ? AppIcon(AppIcons.user, size: size / 2, color: colors.onTone)
          : Text(
              initial,
              style: context.text.loginTitle.copyWith(
                fontSize: size * 26 / 60,
                height: 1.2,
                color: colors.onTone,
              ),
            ),
    );
    final url = this.url;
    return ExcludeSemantics(
      child: url == null || url.isEmpty
          ? fallback
          : ClipOval(
              child: Image(
                // Image.network cannot load data addresses on phones.
                image: url.startsWith('data:')
                    ? MemoryImage(UriData.parse(url).contentAsBytes())
                    : NetworkImage(url) as ImageProvider,
                width: size,
                height: size,
                fit: BoxFit.cover,
                errorBuilder: (_, _, _) => fallback,
              ),
            ),
    );
  }
}

/// A white card with the page margin.
class AppCard extends StatelessWidget {
  const AppCard({
    required this.child,
    this.padding = const EdgeInsets.all(AppSpacing.l),
    this.margin = const EdgeInsets.symmetric(horizontal: AppSpacing.page),
    this.radius = AppRadii.card,
    this.color,
    this.shadow = true,
    this.onTap,
    super.key,
  });

  final Widget child;
  final EdgeInsetsGeometry padding;
  final EdgeInsetsGeometry margin;
  final double radius;

  /// By default the surface colour.
  final Color? color;
  final bool shadow;

  /// Makes the whole card a button.
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final colors = context.colors;
    final shape = BorderRadius.circular(radius);
    Widget card = DecoratedBox(
      decoration: BoxDecoration(
        borderRadius: shape,
        boxShadow: shadow ? colors.cardShadow : null,
      ),
      child: Material(
        color: color ?? colors.surface,
        borderRadius: shape,
        clipBehavior: Clip.antiAlias,
        child: InkWell(
          onTap: onTap,
          child: Padding(padding: padding, child: child),
        ),
      ),
    );
    if (onTap != null) card = PressScale(child: card);
    return Padding(padding: margin, child: card);
  }
}

/// Rows in one card, separated by hairlines. Put 16 between two groups.
class GroupCard extends StatelessWidget {
  const GroupCard({
    required this.children,
    this.margin = const EdgeInsets.symmetric(horizontal: AppSpacing.page),
    this.dividerIndent = 56,
    super.key,
  });

  /// Usually [ListRow]s.
  final List<Widget> children;
  final EdgeInsetsGeometry margin;

  /// 56 lines up with the titles of rows that have icons.
  final double dividerIndent;

  @override
  Widget build(BuildContext context) => AppCard(
    margin: margin,
    padding: const EdgeInsets.symmetric(vertical: 2),
    child: Column(
      children: [
        for (final (index, child) in children.indexed) ...[
          if (index > 0)
            Divider(height: 0.5, thickness: 0.5, indent: dividerIndent),
          child,
        ],
      ],
    ),
  );
}

/// One row of a [GroupCard].
///
/// A row with [onTap] ends in a chevron, except a choice row, which is one with
/// [selected] set: it shows a tick when selected.
class ListRow extends StatelessWidget {
  const ListRow({
    required this.title,
    this.subtitle,
    this.detail,
    this.icon,
    this.tone = IconTone.blue,
    this.leading,
    this.value,
    this.trailing,
    this.trailingAction = false,
    this.slider,
    this.selected,
    this.titleColor,
    this.onTap,
    this.onLongPress,
    super.key,
  });

  final String title;
  final String? subtitle;

  /// A further line below the subtitle.
  final String? detail;

  /// Shown in an [IconCircle] of [tone].
  final AppIcons? icon;
  final IconTone tone;

  /// Instead of [icon], for example a [UserAvatar] of size 30.
  final Widget? leading;

  /// Text on the right, at most 44% of the screen wide.
  final String? value;

  /// A control on the right: switch, play button, edit button.
  final Widget? trailing;

  /// Set when [trailing] is a button of its own, not the row's control: screen
  /// readers then reach it apart from the row.
  final bool trailingAction;

  /// A slider on the right, 38.5% of the screen wide.
  final Widget? slider;
  final bool? selected;
  final Color? titleColor;
  final VoidCallback? onTap;
  final VoidCallback? onLongPress;

  @override
  Widget build(BuildContext context) {
    final colors = context.colors;
    final text = context.text;
    final width = MediaQuery.sizeOf(context).width.clamp(0, AppSizes.content);
    final leading =
        this.leading ?? (icon == null ? null : IconCircle(icon!, tone: tone));
    // With large text a slider or a value beside the title leaves no room for
    // it: they go below.
    final large = MediaQuery.textScalerOf(context).scale(14) > 19;
    final below = large && slider != null;
    final row = ConstrainedBox(
      constraints: const BoxConstraints(minHeight: AppSizes.row),
      child: Padding(
        padding: const EdgeInsets.symmetric(
          horizontal: AppSpacing.ml,
          vertical: AppSpacing.xs,
        ),
        child: Row(
          children: [
            if (leading != null) ...[
              leading,
              const SizedBox(width: AppSpacing.m),
            ],
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    title,
                    style: text.row.copyWith(color: titleColor),
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                  ),
                  if (subtitle case final subtitle?)
                    Text(subtitle, style: text.tiny),
                  if (detail case final detail?)
                    Text(
                      detail,
                      style: text.tiny,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                    ),
                  if (value case final value? when large)
                    Text(value, style: text.rowValue),
                ],
              ),
            ),
            if (value case final value? when !large) ...[
              const SizedBox(width: AppSpacing.xs),
              ConstrainedBox(
                constraints: BoxConstraints(maxWidth: width * 0.44),
                child: Text(
                  value,
                  style: text.rowValue,
                  textAlign: TextAlign.end,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
              ),
            ],
            if (slider case final slider? when !below)
              SizedBox(width: width * 0.385, child: slider),
            if (trailing case final trailing?) ...[
              const SizedBox(width: AppSpacing.xs),
              if (trailingAction)
                Semantics(container: true, child: trailing)
              else
                trailing,
            ],
            if (selected ?? false) ...[
              const SizedBox(width: AppSpacing.xs),
              AppIcon(AppIcons.check, color: colors.primary),
            ],
            if (onTap != null && selected == null) ...[
              const SizedBox(width: AppSpacing.xxs),
              AppIcon(
                AppIcons.next,
                size: AppSizes.chevron,
                color: colors.faint,
              ),
            ],
          ],
        ),
      ),
    );
    Widget result = below
        ? Column(
            children: [
              row,
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: AppSpacing.ml),
                child: slider,
              ),
            ],
          )
        : row;
    if (onTap != null || onLongPress != null) {
      result = Semantics(
        selected: selected,
        child: InkWell(onTap: onTap, onLongPress: onLongPress, child: result),
      );
    }
    return trailingAction
        ? Semantics(container: true, child: result)
        : MergeSemantics(child: result);
  }
}

/// Numbered steps with gradient discs.
class NumberedList extends StatelessWidget {
  const NumberedList(this.items, {this.tone = IconTone.purple, super.key});

  final List<String> items;
  final IconTone tone;

  @override
  Widget build(BuildContext context) => Column(
    spacing: AppSpacing.ml,
    children: [
      for (final (index, item) in items.indexed)
        MergeSemantics(
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Container(
                width: 24,
                height: 24,
                alignment: Alignment.center,
                decoration: BoxDecoration(
                  shape: BoxShape.circle,
                  gradient: context.colors.tone(tone),
                ),
                child: Text(
                  '${index + 1}',
                  style: context.text.tiny.copyWith(
                    color: context.colors.onTone,
                    fontWeight: FontWeight.w600,
                  ),
                ),
              ),
              const SizedBox(width: AppSpacing.m),
              Expanded(child: Text(item, style: context.text.regular)),
            ],
          ),
        ),
    ],
  );
}

/// Something within a page that wants the user's attention.
class NoticeCard extends StatelessWidget {
  const NoticeCard({
    required this.title,
    required this.message,
    this.icon = AppIcons.alert,
    this.color,
    this.actionLabel,
    this.onAction,
    super.key,
  });

  final String title;
  final String message;
  final AppIcons icon;

  /// Of the icon and title; by default the warning colour.
  final Color? color;
  final String? actionLabel;
  final VoidCallback? onAction;

  @override
  Widget build(BuildContext context) {
    final color = this.color ?? context.colors.warning;
    return AppCard(
      child: Semantics(
        liveRegion: true,
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            AppIcon(icon, size: 24, color: color),
            const SizedBox(width: AppSpacing.m),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Text(title, style: context.text.row.copyWith(color: color)),
                  const SizedBox(height: AppSpacing.xxs),
                  Text(message, style: context.text.regular),
                  if (actionLabel case final label?)
                    Align(
                      alignment: AlignmentDirectional.centerEnd,
                      child: TextLink(label: label, onPressed: onAction),
                    ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}
