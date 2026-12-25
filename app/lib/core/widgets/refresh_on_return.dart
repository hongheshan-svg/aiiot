import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

/// Calls [onReturn] when the app comes back to [path] from another page, so a
/// list underneath can reload quietly.
class RefreshOnReturn extends StatefulWidget {
  const RefreshOnReturn({
    required this.path,
    required this.onReturn,
    required this.child,
    super.key,
  });

  final String path;
  final VoidCallback onReturn;
  final Widget child;

  @override
  State<RefreshOnReturn> createState() => _RefreshOnReturnState();
}

class _RefreshOnReturnState extends State<RefreshOnReturn> {
  GoRouter? _router;
  bool _away = false;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final router = GoRouter.of(context);
    if (router == _router) return;
    _router?.routerDelegate.removeListener(_check);
    _router = router..routerDelegate.addListener(_check);
  }

  void _check() {
    final matches = _router!.routerDelegate.currentConfiguration;
    if (matches.isEmpty) return;
    final here = matches.last.matchedLocation == widget.path;
    if (here && _away) {
      // The router notifies while it builds.
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) widget.onReturn();
      });
    }
    _away = !here;
  }

  @override
  void dispose() {
    _router?.routerDelegate.removeListener(_check);
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => widget.child;
}
