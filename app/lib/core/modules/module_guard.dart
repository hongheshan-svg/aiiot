import 'package:material_ui/material_ui.dart';

import '../theme/tokens.dart';
import 'device_strings.dart';

/// Builds something a module supplies; when that throws, [fallback] takes its
/// place and the rest of the page stays.
///
/// What fails further down, while the module's own widgets build, is replaced
/// by [ModuleFailure] alone, see [installModuleErrorWidget].
class ModuleGuard extends StatelessWidget {
  const ModuleGuard({required this.builder, this.fallback, super.key});

  final WidgetBuilder builder;
  final WidgetBuilder? fallback;

  @override
  Widget build(BuildContext context) {
    try {
      return builder(context);
    } catch (error, stack) {
      FlutterError.reportError(
        FlutterErrorDetails(
          exception: error,
          stack: stack,
          library: 'product module',
        ),
      );
      return (fallback ?? (_) => const ModuleFailure())(context);
    }
  }
}

/// A small note in place of a part that could not be drawn.
class ModuleFailure extends StatelessWidget {
  const ModuleFailure({super.key});

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.all(AppSpacing.l),
    child: Text(
      DeviceStrings.partUnavailable(Localizations.localeOf(context)),
      style: Theme.of(context).extension<AppText>()?.small,
      textAlign: TextAlign.center,
    ),
  );
}

/// Flutter's own replacement of a widget that failed to build is huge inside a
/// scrolling page in release builds; this one is small.
void installModuleErrorWidget() {
  ErrorWidget.builder = (details) => const Center(
    heightFactor: 1,
    child: Directionality(
      textDirection: TextDirection.ltr,
      child: Text('…', semanticsLabel: 'unavailable'),
    ),
  );
}
