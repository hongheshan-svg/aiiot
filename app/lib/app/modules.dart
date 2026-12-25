// The composition root of the modules: the only file outside `lib/modules/` that
// imports one. Adding a module is one line here.

import 'package:flutter_riverpod/misc.dart';

import '../core/config/app_config.dart';
import '../core/modules/module_registry.dart';
import '../modules/generic/generic_module.dart';
import '../modules/industrial/industrial_module.dart';
import '../modules/photo_learning/photo_learning_module.dart';
import '../modules/toy/toy_module.dart';

ModuleRegistry buildModules(AppConfig config) => ModuleRegistry(
  fallback: const GenericModule(),
  modules: [
    const ToyModule(),
    const IndustrialModule(),
    // Its backend does not exist yet.
    if (config.backend == Backend.fake) const PhotoLearningModule(),
  ],
);

Override modulesOverride() => moduleRegistryProvider.overrideWith(
  (ref) => buildModules(ref.watch(appConfigProvider)),
);
