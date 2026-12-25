import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../api/page_result.dart';

/// Everything loaded so far of a cursor-paginated list.
@immutable
class Paged<T> {
  const Paged({
    required this.items,
    required this.nextCursor,
    this.loadingMore = false,
    this.moreError,
  });

  final List<T> items;
  final String nextCursor;
  final bool loadingMore;

  /// Set when the last [PagedNotifier.loadMore] failed.
  final Object? moreError;

  bool get hasMore => nextCursor.isNotEmpty;
}

/// Base for list controllers: first page on build, then [loadMore] and
/// [refresh].
abstract class PagedNotifier<T> extends AsyncNotifier<Paged<T>> {
  /// Loads one page. [cursor] is null for the first.
  Future<PageResult<T>> fetch(String? cursor);

  Future<Paged<T>> _first() async {
    final page = await fetch(null);
    return Paged(items: page.items, nextCursor: page.nextCursor);
  }

  @override
  Future<Paged<T>> build() => _first();

  /// Reloads from the first page. Keeps the shown items and throws when it
  /// fails, so the page can report it without losing the list.
  Future<void> refresh() async {
    final first = await _first();
    if (ref.mounted) state = AsyncData(first);
  }

  Future<void> loadMore() async {
    final current = state.value;
    if (current == null || !current.hasMore || current.loadingMore) return;
    final loading = Paged(
      items: current.items,
      nextCursor: current.nextCursor,
      loadingMore: true,
    );
    state = AsyncData(loading);
    Paged<T> next;
    try {
      final page = await fetch(current.nextCursor);
      next = Paged(
        items: [...current.items, ...page.items],
        nextCursor: page.nextCursor,
      );
    } on Exception catch (error) {
      next = Paged(
        items: current.items,
        nextCursor: current.nextCursor,
        moreError: error,
      );
    }
    // A refresh that finished meanwhile wins.
    if (ref.mounted && identical(state.value, loading)) state = AsyncData(next);
  }
}
