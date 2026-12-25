import 'package:dio/dio.dart';
import 'package:uuid/uuid.dart';

import '../errors/api_exception.dart';

/// Runs a generated-client call, turning every failure into [ApiException].
///
/// All HTTP repositories wrap their calls in this.
Future<T> httpCall<T>(Future<T> Function() call) async {
  try {
    return await call();
  } on DioException catch (error, stackTrace) {
    Error.throwWithStackTrace(ApiException.fromDio(error), stackTrace);
  } on ApiException {
    rethrow;
  } catch (error, stackTrace) {
    // Decoding failed: the body does not match the contract.
    Error.throwWithStackTrace(
      ApiException(ApiException.invalidResponse, detail: '$error'),
      stackTrace,
    );
  }
}

/// A fresh `Idempotency-Key`. Create one per user action, not per retry.
String newIdempotencyKey() => const Uuid().v4();
