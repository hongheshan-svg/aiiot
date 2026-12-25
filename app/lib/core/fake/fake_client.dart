import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../errors/api_exception.dart';
import '../session/session_store.dart';
import '../session/token_refresher.dart';
import 'fake_backend.dart';

/// The fake "network": waits, then runs [FakeBackend] code.
class FakeServer {
  FakeServer(this.backend, {this.latency = const Duration(milliseconds: 450)});

  final FakeBackend backend;

  /// Zero in tests.
  final Duration latency;

  /// When set, every call fails with it. Lets tests simulate being offline.
  ApiException? outage;

  /// When set, calls wait for it. Lets tests look at a call in progress.
  Future<void>? hold;

  Future<T> respond<T>(FutureOr<T> Function(FakeBackend backend) action) async {
    if (latency > Duration.zero) await Future<void>.delayed(latency);
    if (hold case final waiting?) await waiting;
    if (outage case final error?) throw error;
    return action(backend);
  }
}

/// What fake repositories call instead of the generated client.
class FakeClient {
  FakeClient({
    required this.server,
    required this.store,
    required this.refresher,
  });

  final FakeServer server;
  final SessionStore store;
  final TokenRefresher refresher;

  /// For operations without bearer authentication.
  Future<T> anonymous<T>(FutureOr<T> Function(FakeBackend backend) action) =>
      server.respond(action);

  /// For everything else: checks the access token and, like the HTTP client,
  /// refreshes once when it has expired.
  Future<T> call<T>(
    FutureOr<T> Function(FakeBackend backend, FakeAccount account) action,
  ) async {
    Future<T> attempt(String? token) => server.respond(
      (backend) => action(backend, backend.authenticate(token)),
    );

    final token = store.current?.accessToken;
    try {
      return await attempt(token);
    } on ApiException catch (error) {
      if (error.status != 401) rethrow;
      await refresher.refresh(staleToken: token);
      return attempt(store.current?.accessToken);
    }
  }
}

final fakeServerProvider = Provider<FakeServer>(
  (ref) => FakeServer(FakeBackend()),
);
