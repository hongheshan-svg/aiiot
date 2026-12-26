// The test's side of tool/phone_helper.py on the Mac, reached through
// `adb reverse`.

import 'dart:convert';
import 'dart:io';

const helperUrl = String.fromEnvironment('PHONE_HELPER');

class Helper {
  final _client = HttpClient()..connectionTimeout = const Duration(seconds: 5);

  Future<Map<String, dynamic>> _send(
    String method,
    String path, [
    Map<String, Object?>? body,
  ]) async {
    final request = await _client.openUrl(method, Uri.parse('$helperUrl$path'));
    if (body != null) {
      final bytes = utf8.encode(jsonEncode(body));
      // The helper reads by length, not in chunks.
      request
        ..headers.contentType = ContentType.json
        ..contentLength = bytes.length
        ..add(bytes);
    }
    final response = await request.close();
    final text = await utf8.decodeStream(response);
    if (response.statusCode != 200) {
      throw StateError('helper: $path answered ${response.statusCode}');
    }
    return jsonDecode(text) as Map<String, dynamic>;
  }

  Future<int> phase() async => (await _send('GET', '/phase'))['phase'] as int;

  Future<String?> smsCode(String phone) async =>
      (await _send(
            'GET',
            '/sms-code?phone=${Uri.encodeQueryComponent(phone)}',
          ))['code']
          as String?;

  /// Starts a simulated toy of the `open` or the `closed` product, replacing
  /// the one with the same [mac].
  Future<void> startToy(
    String product,
    String mac, {
    int turns = 1,
    String? wakeWord,
  }) => _send('POST', '/toy/start', {
    'product': product,
    'mac': mac,
    'turns': turns,
    'wake': ?wakeWord,
  });

  Future<void> stopToy(String mac) => _send('POST', '/toy/stop', {'mac': mac});

  /// `running`, `code`, `turns` and `calls`, the tool calls it received.
  Future<Map<String, dynamic>> toy(String mac) =>
      _send('GET', '/toy?mac=${Uri.encodeQueryComponent(mac)}');

  Future<void> screenshot(String screen, String variant, int top) => _send(
    'POST',
    '/shot',
    {'screen': screen, 'variant': variant, 'top': top},
  );

  /// The phone's back key.
  Future<bool> back() async =>
      (await _send('POST', '/back', {}))['pressed'] as bool;

  Future<void> flow(
    String name, {
    required bool ok,
    required Duration took,
    List<String> errors = const [],
  }) => _send('POST', '/flow', {
    'name': name,
    'ok': ok,
    'seconds': took.inMilliseconds / 1000,
    'errors': errors,
  });

  Future<void> expectedFailure(String reason) =>
      _send('POST', '/expected', {'reason': reason});

  Future<void> log(String line) => _send('POST', '/log', {'line': line});

  /// Asks to have the app stopped and started again.
  Future<void> restart() => _send('POST', '/restart', {});

  Future<void> done() => _send('POST', '/done', {});
}
