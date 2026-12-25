import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/api/api.dart';
import '../../../core/modules/module_registry.dart';
import '../../../core/modules/product_module.dart';
import 'devices_repository_provider.dart';

/// How many devices the user has and which modules draw them. The list has no
/// total, so all pages are read. Devices behind a gateway are not listed.
typedef OwnedDevices = ({int count, Set<ProductModule> modules});

final ownedDevicesProvider = FutureProvider.autoDispose<OwnedDevices>((
  ref,
) async {
  final repository = ref.watch(devicesRepositoryProvider);
  final registry = ref.watch(moduleRegistryProvider);
  var count = 0;
  final modules = <ProductModule>{};
  String? cursor;
  do {
    final PageResult<Device> page = await repository.list(cursor: cursor);
    count += page.items.length;
    modules.addAll(page.items.map((d) => registry.of(d.display.module)));
    cursor = page.nextCursor.isEmpty ? null : page.nextCursor;
  } while (cursor != null);
  return (count: count, modules: modules);
});
