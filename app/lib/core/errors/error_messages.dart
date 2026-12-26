import 'package:flutter/widgets.dart';

import '../api/generated/app_api.dart' show ErrorCode;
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
  // The one case where the detail says more than the code: the server ends it
  // with the code of the refusal.
  if (error.matches(ErrorCode.deviceServiceFailed) &&
      (error.detail?.endsWith('(link_not_encrypted)') ?? false)) {
    return _linkNotEncrypted[language] ??
        _linkNotEncrypted[appLocales.first.code]!;
  }
  return messages[error.code] ?? fallback;
}

const _linkNotEncrypted = {
  'zh': '设备的连接没有加密，所以控制功能已关闭',
  'en': "The connection to the device isn't encrypted, so control is switched off.",
};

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
  'upload.too_large': '文件太大了，超过了大小限制',
  'upload.unsupported_type': '这个文件格式不支持',
  'audio.too_short': '录音太短了，请重新录',
  'audio.too_long': '录音太长了，请重新录',
  'audio.too_noisy': '周围太吵了，请换个安静的地方重录',
  'device.not_found': '找不到这台设备，它可能已经解绑',
  'device.owner_required': '只有设备的主人可以这样做',
  'wake_word.unsupported': '这台设备没有唤醒词功能',
  'wake_recording.unavailable': '现在不收集录音',
  'wake_recording.consent_outdated': '说明更新了，请看过新的内容再决定',
  'wake_check.unavailable': '这台设备现在没有云端校验',
  'wake_check.consent_outdated': '说明更新了，请看过新的内容再决定',
  'wake_check.provider_changed': '语音服务商换了，请看过后再决定',
  'device.activation_code_invalid': '没有找到对应的设备，请核对激活码',
  'device.activation_code_expired': '激活码已过期，请重启设备获取新的',
  'device.already_bound': '这台设备已经被别人绑定了',
  'device.disabled': '这台设备已被停用，请联系客服',
  'device.bound_through_gateway': '它接在网关后面，请从网关移除',
  'alarm.not_found': '找不到这条告警，它可能已经删除',
  'device.proof_required': '这台设备没有通过身份验证，暂时不能绑定，请联系客服',
  'device.offline': '设备不在线，请先唤醒它',
  'device.timeout': '设备没有回应，请稍后再试',
  'device.service_not_found': '这台设备不支持此操作',
  'device.service_failed': '设备没能完成这个操作',
  'device.voice_lock_requires_voiceprint': '请先录入至少一位家庭成员的声音',
  'firmware.nothing_to_upgrade': '现在没有可以升级的版本',
  'firmware.upgrade_in_progress': '正在升级中，请稍等',
  'firmware.unavailable': '暂时还不能查看或升级固件',
  'agent.not_found': '找不到这个角色，它可能已被删除',
  'agent.template_read_only': '官方角色不能修改',
  'agent.limit_reached': '自建角色已达上限，请先删除一个',
  'agent.content_rejected': '有内容不适合孩子，请修改后再保存',
  'agent.voice_unavailable': '这个声音暂时不能用，请换一个',
  'agent.customization_disabled': '这个功能暂未开放',
  'voice.not_found': '找不到这个声音，它可能已被删除',
  'voice.preset_read_only': '系统自带的声音不能删除',
  'voice.limit_reached': '录制的声音已达上限，请先删除一个',
  'voice.clone_unavailable': '暂时不能制作新的声音，请稍后再试',
  'member.not_found': '没有找到这个家庭成员',
  'member.limit_reached': '成员数量已达上限',
  'member.content_rejected': '这个称呼不适合孩子，请换一个',
  'voiceprint.speaker_mismatch': '听起来不像同一个人，请重录',
  'voiceprint.too_similar': '和已登记的家人声音太像，分不清',
  'voiceprint.unavailable': '认人功能现在用不了，请稍后再试',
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
  'upload.too_large': 'That file is over the size limit.',
  'upload.unsupported_type': "That file format isn't supported.",
  'audio.too_short': 'The recording is too short. Record it again.',
  'audio.too_long': 'The recording is too long. Record it again.',
  'audio.too_noisy': 'It was too noisy. Find a quiet place and record again.',
  'device.not_found': "This device can't be found. It may have been removed.",
  'device.owner_required': "Only the device's owner can do this.",
  'wake_word.unsupported': 'This device has no wake word.',
  'wake_recording.unavailable': 'Recordings are not collected at the moment.',
  'wake_recording.consent_outdated':
      'The text has changed. Read the new one before deciding.',
  'wake_check.unavailable':
      'The cloud check is not available for this device at the moment.',
  'wake_check.consent_outdated':
      'The text has changed. Read the new one before deciding.',
  'wake_check.provider_changed':
      'The speech provider has changed. Look again before deciding.',
  'device.activation_code_invalid': 'No device matches this code. Check it.',
  'device.activation_code_expired':
      'This code has expired. Restart the device to get a new one.',
  'device.already_bound': 'This device already belongs to someone else.',
  'device.disabled': 'This device is disabled. Contact support.',
  'device.bound_through_gateway':
      'It is connected through a gateway; remove the gateway instead.',
  'alarm.not_found': "This alarm can't be found. It may have been deleted.",
  'device.proof_required': "This device hasn't proved it is genuine, so it can't be added. Contact support.",
  'device.offline': 'The device is offline. Wake it up first.',
  'device.timeout': "The device didn't answer. Try again shortly.",
  'device.service_not_found': "This device can't do that.",
  'device.service_failed': "The device couldn't finish that.",
  'device.voice_lock_requires_voiceprint':
      "Record at least one family member's voice first.",
  'firmware.nothing_to_upgrade': 'There is no update to install.',
  'firmware.upgrade_in_progress': 'An update is already under way.',
  'firmware.unavailable': "Firmware can't be checked or updated yet.",
  'agent.not_found': "This character can't be found. It may have been deleted.",
  'agent.template_read_only': "Built-in characters can't be changed.",
  'agent.limit_reached':
      'You have the maximum number of characters. Delete one first.',
  'agent.content_rejected':
      "Some text isn't suitable for children. Change it and save again.",
  'agent.voice_unavailable': "This voice isn't available. Choose another.",
  'agent.customization_disabled': "This feature isn't available.",
  'voice.not_found': "This voice can't be found. It may have been deleted.",
  'voice.preset_read_only': "Built-in voices can't be deleted.",
  'voice.limit_reached':
      'You have the maximum number of voices. Delete one first.',
  'voice.clone_unavailable':
      "New voices can't be made right now. Try again later.",
  'member.not_found': "This family member can't be found.",
  'member.limit_reached': 'You have the maximum number of family members.',
  'member.content_rejected':
      "This name isn't suitable for children. Choose another.",
  'voiceprint.speaker_mismatch':
      "These don't sound like one person. Record again.",
  'voiceprint.too_similar':
      "This voice is too close to another member's to tell apart.",
  'voiceprint.unavailable':
      "Voice recognition isn't available right now. Try again later.",
  'chat.session_not_found': 'This conversation is gone.',
  'client.network': 'No connection. Check your network and try again.',
  'client.timeout': 'The connection is too slow. Try again shortly.',
  'client.cancelled': 'Cancelled.',
  'client.invalid_response':
      'The server sent something unexpected. Try again later.',
};
