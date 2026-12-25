import 'dart:async';
import 'dart:convert';

import 'package:aiiot_app/core/api/api.dart';
import 'package:aiiot_app/core/api/api_providers.dart';
import 'package:aiiot_app/core/api/http_call.dart';
import 'package:aiiot_app/core/session/session_store.dart';
import 'package:dio/dio.dart';
import 'package:flutter/widgets.dart' show Locale;
import 'package:flutter_test/flutter_test.dart';

import '../support/harness.dart';
import '../support/http_stub.dart';

final _user = User(
  id: '0193f9a0-0001-7000-8000-000000000001',
  nickname: '小满妈妈',
  createdAt: DateTime.utc(2026),
);

Map<String, Object?> _tokens(String suffix) => {
  'access_token': 'access-$suffix',
  'refresh_token': 'refresh-$suffix',
  'expires_in': 900,
  'user': _user.toJson(),
};

const _emptyPage = {'items': <Object?>[], 'next_cursor': ''};

void main() {
  late HttpStub stub;

  Future<Harness> start(
    StubHandler handler, {
    Locale locale = const Locale('zh', 'CN'),
    bool signedIn = true,
  }) async {
    stub = HttpStub(handler);
    final harness = Harness(http: stub, locale: locale);
    if (signedIn) {
      await harness.session.save(
        Session(
          accessToken: 'access-1',
          refreshToken: 'refresh-1',
          user: _user,
        ),
      );
    }
    return harness;
  }

  AppApi api(Harness harness) => harness.container.read(appApiProvider);

  int refreshes() => stub.requests
      .where((request) => request.path.endsWith('/auth/refresh'))
      .length;

  /// Accepts only `access-2`, which a refresh with `refresh-1` hands out.
  ResponseBody expiredFirst(RequestOptions request) {
    if (request.path.endsWith('/auth/refresh')) return jsonBody(_tokens('2'));
    return request.headers['Authorization'] == 'Bearer access-2'
        ? jsonBody(_emptyPage)
        : problemBody(401, 'auth.token_expired');
  }

  group('headers', () {
    test('every request names the app key and the language', () async {
      final harness = await start((_) => jsonBody(_emptyPage));
      await api(harness).devices.listDevices(limit: 5);

      final request = stub.requests.single;
      expect(
        request.uri.toString(),
        'https://api.test/api/app/v1/devices?limit=5',
      );
      expect(request.headers['X-App-Key'], 'test-key');
      expect(request.headers['Accept-Language'], 'zh-CN');
      expect(request.headers['Authorization'], 'Bearer access-1');
    });

    test('the language follows the app', () async {
      final harness = await start(
        (_) => jsonBody(_emptyPage),
        locale: const Locale('en', 'GB'),
      );
      await api(harness).devices.listDevices();
      expect(stub.requests.single.headers['Accept-Language'], 'en');
    });

    test('public operations do not carry the token', () async {
      final harness = await start(
        (_) => jsonBody({'resend_after': 60, 'expires_in': 300}),
      );
      await api(harness).auth
          .sendSmsCode(body: const SmsSendRequest(phone: '+8613800138000'));
      expect(stub.authorizations.single, isNull);
      expect(stub.requests.single.headers['X-App-Key'], 'test-key');
    });
  });

  group('refresh', () {
    test('a 401 refreshes, saves the new pair and retries', () async {
      final harness = await start(expiredFirst);
      await api(harness).devices.listDevices();

      expect(stub.authorizations, ['Bearer access-1', null, 'Bearer access-2']);
      expect(jsonDecode(utf8.decode(stub.bodies[1])), {
        'refresh_token': 'refresh-1',
      });
      expect(harness.session.current?.refreshToken, 'refresh-2');
      expect(harness.secureStore.values.values.single, contains('refresh-2'));
    });

    test('concurrent 401s share one refresh', () async {
      final gate = Completer<void>();
      final harness = await start((request) async {
        if (request.path.endsWith('/auth/refresh')) await gate.future;
        return expiredFirst(request);
      });
      final calls = Future.wait([
        for (var i = 0; i < 5; i++) api(harness).devices.listDevices(),
      ]);
      await pumpEventQueue();
      expect(refreshes(), 1);
      gate.complete();

      expect(await calls, hasLength(5));
      expect(refreshes(), 1);
    });

    test('a 401 arriving after the refresh retries without another', () async {
      final late = Completer<void>();
      var first = true;
      final harness = await start((request) async {
        if (request.path.endsWith('/agents') && first) {
          first = false;
          await late.future;
        }
        return expiredFirst(request);
      });
      final slow = api(harness).agents.listAgents();
      await api(harness).devices.listDevices();
      late.complete();
      await slow;
      expect(refreshes(), 1);
    });

    test('a refused refresh token ends the session', () async {
      final harness = await start(
        (request) => problemBody(
          401,
          request.path.endsWith('/auth/refresh')
              ? 'auth.refresh_token_invalid'
              : 'auth.token_expired',
        ),
      );
      final calls = [
        for (var i = 0; i < 3; i++)
          httpCall(() => api(harness).devices.listDevices()),
      ];
      for (final call in calls) {
        await expectLater(call, throwsCode(ErrorCode.authRefreshTokenInvalid));
      }
      expect(refreshes(), 1);
      expect(harness.session.current, isNull);
      expect(harness.session.lastEnd, SessionEnd.expired);
      expect(harness.secureStore.values, isEmpty);
    });

    test('failing to reach the server keeps the session', () async {
      final harness = await start((request) {
        if (request.path.endsWith('/auth/refresh')) {
          throw DioException.connectionError(
            requestOptions: request,
            reason: 'offline',
          );
        }
        return problemBody(401, 'auth.token_expired');
      });
      await expectLater(
        httpCall(() => api(harness).devices.listDevices()),
        throwsA(
          isA<ApiException>().having(
            (e) => e.code,
            'code',
            ApiException.network,
          ),
        ),
      );
      expect(harness.session.current?.refreshToken, 'refresh-1');
    });

    test('a second 401 is reported, not refreshed again', () async {
      final harness = await start(
        (request) => request.path.endsWith('/auth/refresh')
            ? jsonBody(_tokens('2'))
            : problemBody(401, 'auth.token_invalid'),
      );
      await expectLater(
        httpCall(() => api(harness).devices.listDevices()),
        throwsCode(ErrorCode.authTokenInvalid),
      );
      expect(refreshes(), 1);
    });

    test('signing out during a refresh is not undone by it', () async {
      final gate = Completer<void>();
      final harness = await start((request) async {
        if (request.path.endsWith('/auth/refresh')) await gate.future;
        return expiredFirst(request);
      });
      final call = expectLater(
        httpCall(() => api(harness).devices.listDevices()),
        throwsCode(ErrorCode.authTokenInvalid),
      );
      await pumpEventQueue();
      await harness.session.end(SessionEnd.signedOut);
      gate.complete();
      await call;
      expect(harness.session.current, isNull);
      expect(harness.session.lastEnd, SessionEnd.signedOut);
    });

    test('an upload is sent again in full after a refresh', () async {
      final harness = await start((request) {
        if (request.path.endsWith('/uploads/images') &&
            request.headers['Authorization'] == 'Bearer access-2') {
          return jsonBody({'url': 'https://cdn.test/a.png'}, status: 201);
        }
        return expiredFirst(request);
      });
      final image = await api(harness).uploads.uploadImage(
        file: MultipartFile.fromString('picture', filename: 'a.png'),
      );
      expect(image.url, 'https://cdn.test/a.png');
      expect(utf8.decode(stub.bodies.first), contains('picture'));
      expect(utf8.decode(stub.bodies.last), contains('picture'));
    });
  });
}
