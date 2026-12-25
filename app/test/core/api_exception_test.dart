import 'dart:io';

import 'package:aiiot_app/core/api/api.dart';
import 'package:aiiot_app/core/api/api_providers.dart';
import 'package:aiiot_app/core/api/http_call.dart';
import 'package:aiiot_app/core/errors/error_messages.dart';
import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';

import '../support/harness.dart';
import '../support/http_stub.dart';

void main() {
  Future<ApiException> failure(StubHandler handler) async {
    final harness = Harness(http: HttpStub(handler));
    try {
      await httpCall(
        () => harness.container
            .read(appApiProvider)
            .auth
            .loginWithEmail(
              body: const EmailLoginRequest(email: 'a@b.cd', password: 'x'),
            ),
      );
    } on ApiException catch (error) {
      return error;
    }
    fail('expected an ApiException');
  }

  test('a problem document keeps its code and details', () async {
    final error = await failure(
      (_) => problemBody(
        422,
        'request.validation_failed',
        more: {
          'detail': 'two fields',
          'request_id': 'r-1',
          'errors': [
            {'field': 'email', 'code': 'invalid_format', 'message': 'x'},
            {'field': 'password', 'code': 'too_short'},
          ],
        },
      ),
    );
    expect(error.matches(ErrorCode.requestValidationFailed), isTrue);
    expect(error.status, 422);
    expect(error.detail, 'two fields');
    expect(error.requestId, 'r-1');
    expect(error.fields.map((f) => '${f.field}:${f.code}'), [
      'email:invalid_format',
      'password:too_short',
    ]);
  });

  test('Retry-After is read from the header', () async {
    final error = await failure(
      (_) => problemBody(
        429,
        'request.rate_limited',
        headers: {
          'retry-after': ['30'],
        },
      ),
    );
    expect(error.retryAfter, const Duration(seconds: 30));
  });

  test('a code added later is kept', () async {
    final error = await failure((_) => problemBody(409, 'future.code'));
    expect(error.code, 'future.code');
    expect(errorMessageFor(error, language: 'en'), contains('went wrong'));
  });

  test('an answer that is no problem document', () async {
    final error = await failure(
      (_) => ResponseBody.fromString(
        '<html>',
        502,
        headers: {
          Headers.contentTypeHeader: ['text/html'],
        },
      ),
    );
    expect(error.code, ApiException.invalidResponse);
    expect(error.status, 502);
  });

  test('a body that does not match the contract', () async {
    final error = await failure((_) => jsonBody({'access_token': 1}));
    expect(error.code, ApiException.invalidResponse);
  });

  test('timeouts and lost connections', () async {
    final timeout = await failure(
      (request) => throw DioException.receiveTimeout(
        timeout: const Duration(seconds: 1),
        requestOptions: request,
      ),
    );
    expect(timeout.code, ApiException.timeout);
    final offline = await failure((_) => throw const SocketException('down'));
    expect(offline.code, ApiException.network);
  });
}
