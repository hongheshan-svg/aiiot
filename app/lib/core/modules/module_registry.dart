import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'product_module.dart';

/// The modules of this build.
class ModuleRegistry {
  ModuleRegistry({required this.fallback, this.modules = const []})
    : _byName = {
        for (final module in modules)
          for (final name in module.names) name: module,
      };

  /// The generic module: draws any product from what the server sends.
  final ProductModule fallback;
  final List<ProductModule> modules;
  final Map<String, ProductModule> _byName;

  /// The module for `display.module`.
  ProductModule of(String? name) => _byName[name] ?? fallback;

  Iterable<ProductModule> get all => [...modules, fallback];

  /// What every module adds to a page. One that fails adds nothing.
  List<T> gather<T>(List<T> Function(ProductModule module) part) {
    final gathered = <T>[];
    for (final module in all) {
      try {
        gathered.addAll(part(module));
      } catch (error, stack) {
        FlutterError.reportError(
          FlutterErrorDetails(exception: error, stack: stack),
        );
      }
    }
    return gathered;
  }
}

/// Set by the composition root, `lib/app/modules.dart`.
final moduleRegistryProvider = Provider<ModuleRegistry>(
  (ref) => throw StateError('moduleRegistryProvider is not overridden'),
);
