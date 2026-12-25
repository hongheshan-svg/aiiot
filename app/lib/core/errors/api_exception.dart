import 'package:dio/dio.dart';
import 'package:flutter/foundation.dart';

import '../api/generated/app_api.dart' show ErrorCode;

/// A refused field of a `request.validation_failed` problem.
@immutable
class FieldProblem {
  const FieldProblem(this.field, this.code);

  final String field;
  final String code;
}

/// The only exception repositories throw.
///
/// [code] is one of the contract's `ErrorCode` values, a code added to the
/// server later, or one of the `client.*` codes below for failures that never
/// produced a problem document.
@immutable
class ApiException implements Exception {
  const ApiException(
    this.code, {
    this.status,
    this.detail,
    this.requestId,
    this.retryAfter,
    this.fields = const [],
  });

  /// For fakes and tests: the error the server would send.
  ApiException.known(ErrorCode code, int status, {Duration? retryAfter})
    : this(code.toJson(), status: status, retryAfter: retryAfter);

  factory ApiException.fromDio(DioException error) {
    final nested = error.error;
    if (nested is ApiException) return nested;
    final response = error.response;
    if (response != null) return ApiException.fromResponse(response);
    return switch (error.type) {
      DioExceptionType.connectionTimeout ||
      DioExceptionType.sendTimeout ||
      DioExceptionType.receiveTimeout => const ApiException(timeout),
      DioExceptionType.cancel => const ApiException(cancelled),
      _ => const ApiException(network),
    };
  }

  factory ApiException.fromResponse(Response<dynamic> response) {
    final status = response.statusCode;
    final seconds = int.tryParse(response.headers.value('retry-after') ?? '');
    final retryAfter = seconds == null ? null : Duration(seconds: seconds);
    final Object? body = response.data;
    // A proxy may answer with HTML or nothing; only trust a problem document.
    if (body is! Map || body['code'] is! String) {
      return ApiException(
        invalidResponse,
        status: status,
        retryAfter: retryAfter,
      );
    }
    final Object? errors = body['errors'];
    final Object? detail = body['detail'];
    final Object? requestId = body['request_id'];
    return ApiException(
      body['code'] as String,
      status: status,
      detail: detail is String ? detail : null,
      requestId: requestId is String ? requestId : null,
      retryAfter: retryAfter,
      fields: [
        if (errors is List)
          for (final Object? item in errors)
            if (item case {
              'field': final String field,
              'code': final String code,
            })
              FieldProblem(field, code),
      ],
    );
  }

  /// The server could not be reached.
  static const network = 'client.network';
  static const timeout = 'client.timeout';
  static const cancelled = 'client.cancelled';

  /// The answer does not follow the contract.
  static const invalidResponse = 'client.invalid_response';

  static const clientCodes = [network, timeout, cancelled, invalidResponse];

  final String code;
  final int? status;

  /// Server-side explanation, for logs only. Never show or branch on it.
  final String? detail;
  final String? requestId;
  final Duration? retryAfter;
  final List<FieldProblem> fields;

  bool matches(ErrorCode other) => other.toJson() == code;

  /// Whether the server may have done what was asked in spite of this.
  bool get outcomeUnknown =>
      code == timeout ||
      code == network ||
      code == cancelled ||
      code == invalidResponse ||
      code == ErrorCode.serverInternal.toJson();

  /// Whether a token refresh failing this way means the session is over.
  bool get endsSession => status == 401 || status == 403;

  @override
  String toString() =>
      'ApiException($code, status: $status, requestId: $requestId)';
}
