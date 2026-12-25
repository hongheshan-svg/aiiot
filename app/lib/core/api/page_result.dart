import 'package:flutter/foundation.dart';

/// One page of a cursor-paginated list.
@immutable
class PageResult<T> {
  const PageResult(this.items, {this.nextCursor = ''});

  final List<T> items;

  /// Empty on the last page.
  final String nextCursor;
}
