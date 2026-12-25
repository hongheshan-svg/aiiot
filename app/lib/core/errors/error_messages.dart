import 'package:flutter/widgets.dart';

import '../i18n/locales.dart';
import 'api_exception.dart';

/// Localised text for an error, chosen by its `code`.
///
/// A feature that wants other words for a code checks it first and falls back
/// to this.
String errorMessage(BuildContext context, Object error) => errorMessageFor(
  error,
  language: Localizations.localeOf(context).languageCode,
);

String errorMessageFor(Object error, {required String language}) {
  final messages = _messages[language] ?? _messages[appLocales.first.code]!;
  final fallback = messages['server.internal']!;
  if (error is! ApiException) return fallback;
  return messages[error.code] ?? fallback;
}

/// Codes with a text of their own. A test checks them against the contract.
Set<String> translatedErrorCodes(String language) =>
    _messages[language]?.keys.toSet() ?? const {};

const _messages = {'zh': _zh, 'en': _en};

const _zh = {
  'request.malformed': '请求没有被识别，请更新 App 后再试',
  'request.validation_failed': '有内容不符合要求，请检查后再试',
  'request.rate_limited': '操作太频繁了，请稍等一会儿再试',
  'request.idempotency_conflict': '这次操作和上一次冲突了，请重新提交',
  'server.internal': '服务器出了点问题，请稍后再试',
  'server.unavailable': '服务正在维护，请稍后再试',
  'app.unknown_key': '这个版本的 App 无法使用，请更新',
  'app.suspended': '服务已暂停，请联系客服',
  'app.tenant_mismatch': '这个账号不能在此 App 中使用',
  'app.feature_disabled': '这个功能暂未开放',
  'auth.token_invalid': '登录已失效，请重新登录',
  'auth.token_expired': '登录已过期，请重新登录',
  'auth.refresh_token_invalid': '登录已过期，请重新登录',
  'auth.account_disabled': '这个账号已被停用，请联系客服',
  'auth.invalid_code': '验证码不对，请检查后重新输入',
  'auth.code_expired': '验证码已过期，请重新获取',
  'auth.too_many_attempts': '尝试次数太多，请稍后再试',
  'auth.sms_send_failed': '短信没有发出去，请稍后再试',
  'auth.invalid_credentials': '邮箱或密码不对',
  'auth.email_taken': '这个邮箱已经注册过了，请直接登录',
  'upload.too_large': '图片太大了，请选 5 MB 以内的',
  'upload.unsupported_type': '请选择 JPG、PNG 或 WebP 图片',
  'device.not_found': '找不到这台设备，它可能已经解绑',
  'device.owner_required': '只有设备的主人可以这样做',
  'device.activation_code_invalid': '没有找到对应的玩具，请核对激活码',
  'device.activation_code_expired': '激活码已过期，请重启玩具获取新的',
  'device.already_bound': '这台设备已经被别人绑定了',
  'device.disabled': '这台设备已被停用，请联系客服',
  'device.offline': '设备不在线，请先唤醒它',
  'device.timeout': '设备没有回应，请稍后再试',
  'device.service_not_found': '这台设备不支持此操作',
  'device.service_failed': '设备没能完成这个操作',
  'agent.not_found': '找不到这个角色，它可能已被删除',
  'agent.template_read_only': '官方角色不能修改',
  'agent.limit_reached': '自建角色已达上限，请先删除一个',
  'agent.content_rejected': '有内容不适合孩子，请修改后再保存',
  'agent.voice_unavailable': '这个声音暂时不能用，请换一个',
  'chat.session_not_found': '这段对话已经不在了',
  'client.network': '连不上网络，请检查后重试',
  'client.timeout': '网络太慢了，请稍后重试',
  'client.cancelled': '操作已取消',
  'client.invalid_response': '服务器的回应无法识别，请稍后再试',
};

const _en = {
  'request.malformed':
      "The request wasn't understood. Update the app and try again.",
  'request.validation_failed':
      "Something you entered isn't valid. Check it and try again.",
  'request.rate_limited': 'Too many tries. Wait a moment, then try again.',
  'request.idempotency_conflict':
      'This clashes with your last request. Submit it again.',
  'server.internal': 'Something went wrong on our side. Try again later.',
  'server.unavailable': 'The service is down for maintenance. Try again later.',
  'app.unknown_key':
      'This version of the app no longer works. Update it to continue.',
  'app.suspended': 'This service is suspended. Contact support.',
  'app.tenant_mismatch': "This account can't be used in this app.",
  'app.feature_disabled': "This feature isn't available.",
  'auth.token_invalid': "You've been signed out. Sign in again.",
  'auth.token_expired': 'Your session has expired. Sign in again.',
  'auth.refresh_token_invalid': 'Your session has expired. Sign in again.',
  'auth.account_disabled': 'This account is disabled. Contact support.',
  'auth.invalid_code': "That code isn't right. Check it and enter it again.",
  'auth.code_expired': 'That code has expired. Get a new one.',
  'auth.too_many_attempts': 'Too many tries. Wait a while, then try again.',
  'auth.sms_send_failed': "The text message couldn't be sent. Try again later.",
  'auth.invalid_credentials': 'The email or password is wrong.',
  'auth.email_taken': 'This email already has an account. Sign in instead.',
  'upload.too_large': 'That image is too large. Choose one under 5 MB.',
  'upload.unsupported_type': 'Choose a JPG, PNG or WebP image.',
  'device.not_found': "This device can't be found. It may have been removed.",
  'device.owner_required': "Only the device's owner can do this.",
  'device.activation_code_invalid':
      'No toy matches this code. Check the digits.',
  'device.activation_code_expired':
      'This code has expired. Restart the toy to get a new one.',
  'device.already_bound': 'This device already belongs to someone else.',
  'device.disabled': 'This device is disabled. Contact support.',
  'device.offline': 'The device is offline. Wake it up first.',
  'device.timeout': "The device didn't answer. Try again shortly.",
  'device.service_not_found': "This device can't do that.",
  'device.service_failed': "The device couldn't finish that.",
  'agent.not_found': "This character can't be found. It may have been deleted.",
  'agent.template_read_only': "Built-in characters can't be changed.",
  'agent.limit_reached':
      'You have the maximum number of characters. Delete one first.',
  'agent.content_rejected':
      "Some text isn't suitable for children. Change it and save again.",
  'agent.voice_unavailable': "This voice isn't available. Choose another.",
  'chat.session_not_found': 'This conversation is gone.',
  'client.network': 'No connection. Check your network and try again.',
  'client.timeout': 'The connection is too slow. Try again shortly.',
  'client.cancelled': 'Cancelled.',
  'client.invalid_response':
      'The server sent something unexpected. Try again later.',
};
