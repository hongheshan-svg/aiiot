// The shell, the shared pages and the routing know the module contract only:
// they import no module and name no kind of product.

import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

/// The composition root, the one place that lists the modules.
const _root = 'lib/app/modules.dart';

/// Sample data stands in for a server, which knows kinds of product.
bool _sample(String path) =>
    path.startsWith('lib/core/fake/') ||
    path.startsWith('lib/core/api/generated/') ||
    RegExp(r'^lib/features/[^/]+/data/fake_').hasMatch(path);

final _kinds = RegExp(
  r'ai_?toy|\btoys?\b|玩具|industrial|modbus|仪表|电表|photo_?learning|识物',
  caseSensitive: false,
);

Iterable<File> _shared() => [
  for (final directory in ['lib/core', 'lib/features', 'lib/app'])
    ...Directory(directory)
        .listSync(recursive: true)
        .whereType<File>()
        .where((file) => file.path.endsWith('.dart') && file.path != _root),
];

void main() {
  test('nothing shared imports a module', () {
    final imports = RegExp(r'''^\s*(?:import|export)\s+['"]([^'"]+)['"]''');
    final found = [
      for (final file in _shared())
        for (final line in file.readAsLinesSync())
          if (imports.firstMatch(line)?.group(1) case final target?
              when _resolved(file, target).startsWith('lib/modules/'))
            '${file.path}: $target',
    ];
    expect(found, isEmpty);
  });

  test('nothing shared names a kind of product', () {
    final found = [
      for (final file in _shared())
        if (!_sample(file.path))
          for (final (index, line) in file.readAsLinesSync().indexed)
            if (_kinds.hasMatch(line.split(RegExp(r'(?<![:\w])//')).first))
              '${file.path}:${index + 1}: ${line.trim()}',
    ];
    expect(found, isEmpty);
  });
}

/// Where a relative import of [file] leads.
String _resolved(File file, String target) => target.startsWith('package:')
    ? target.replaceFirst('package:aiiot_app/', 'lib/')
    : Uri.file(file.path).resolve(target).path;
