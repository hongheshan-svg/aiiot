import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../core/i18n/core_strings.dart';
import '../core/theme/tokens.dart';
import '../core/widgets/app_icons.dart';
import 'sections.dart';

/// The tabs of `sections.dart`. Each keeps its own state while another is shown.
class AppShell extends StatelessWidget {
  const AppShell({required this.shell, super.key});

  final StatefulNavigationShell shell;

  @override
  Widget build(BuildContext context) {
    final strings = CoreStrings.of(context);
    final tabs = appSections.where((section) => section.isTab).toList();
    return Scaffold(
      body: shell,
      bottomNavigationBar: ColoredBox(
        color: context.colors.tabBar,
        child: SafeArea(
          top: false,
          child: Row(
            children: [
              for (final (index, section) in tabs.indexed)
                Expanded(
                  child: _Tab(
                    key: ValueKey('tab.${section.path}'),
                    section: section,
                    label: section.label(strings),
                    selected: index == shell.currentIndex,
                    // Tapping the current tab returns to its first page.
                    onTap: () => shell.goBranch(
                      index,
                      initialLocation: index == shell.currentIndex,
                    ),
                  ),
                ),
            ],
          ),
        ),
      ),
    );
  }
}

class _Tab extends StatelessWidget {
  const _Tab({
    required this.section,
    required this.label,
    required this.selected,
    required this.onTap,
    super.key,
  });

  final AppSection section;
  final String label;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final colors = context.colors;
    return Semantics(
      button: true,
      selected: selected,
      child: InkWell(
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.symmetric(vertical: AppSpacing.xs),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              AppIcon(
                section.icon,
                size: AppSizes.tabIcon,
                color: selected ? colors.primary : colors.tabIdle,
              ),
              const SizedBox(height: AppSpacing.xxs),
              Text(
                label,
                style: context.text.tab.copyWith(
                  color: selected ? colors.primaryText : colors.muted,
                  fontWeight: selected ? FontWeight.w600 : null,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
