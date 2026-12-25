import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:dio/dio.dart';

typedef StubHandler = FutureOr<ResponseBody> Function(RequestOptions request);

/// Answers dio requests from a function and records them.
class HttpStub implements HttpClientAdapter {
  HttpStub(this.handler);

  final StubHandler handler;
  final List<RequestOptions> requests = [];

  /// The bearer token each recorded request carried.
  final List<Object?> authorizations = [];

  /// The bytes each recorded request sent.
  final List<List<int>> bodies = [];

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<Uint8List>? requestStream,
    Future<void>? cancelFuture,
  ) async {
    requests.add(options);
    authorizations.add(options.headers['Authorization']);
    bodies.add([if (requestStream != null) ...await _bytes(requestStream)]);
    return handler(options);
  }

  static Future<List<int>> _bytes(Stream<List<int>> stream) =>
      stream.fold([], (all, chunk) => all..addAll(chunk));

  @override
  void close({bool force = false}) {}
}

ResponseBody jsonBody(
  Object? body, {
  int status = 200,
  String type = 'application/json',
  Map<String, List<String>> headers = const {},
}) => ResponseBody.fromString(
  jsonEncode(body),
  status,
  headers: {
    Headers.contentTypeHeader: [type],
    ...headers,
  },
);

ResponseBody problemBody(
  int status,
  String code, {
  Map<String, Object?> more = const {},
  Map<String, List<String>> headers = const {},
}) => jsonBody(
  {
    'type': 'about:blank',
    'title': 'title',
    'status': status,
    'code': code,
    ...more,
  },
  status: status,
  type: 'application/problem+json',
  headers: headers,
);
