import 'package:flutter/widgets.dart';
import 'package:intl/intl.dart';

import '../../core/i18n/strings.dart';

abstract class AuthStrings {
  const AuthStrings();

  static const all = Strings<AuthStrings>({
    'zh': _AuthStringsZh(),
    'en': _AuthStringsEn(),
  });

  static AuthStrings of(BuildContext context) => all.of(context);

  String get byPhone;
  String get byEmail;
  String get phone;
  String get code;
  String get sendCode;
  String get sending;
  String get codeSent;
  String get email;
  String get password;
  String get nickname;
  String get confirmPassword;
  String get loginByPhone;
  String get login;
  String get register;
  String get goRegister;
  String get goLogin;
  String get registerTitle;
  String get registered;
  String welcome(String brand);
  String get tagline;
  String get callingCode;
  String regionName(String region);
  String get phoneInvalid;
  String get codeInvalid;
  String get emailInvalid;
  String get passwordRequired;
  String get passwordLength;
  String get passwordMismatch;
  String get nicknameRequired;
  String get agreeRequired;
  String get sessionExpired;
  String get fillDemo;
  String get noMethods;
  String resendIn(int seconds);
  String smsDevHint(String code, String phone);
  String emailDevHint(String email, String password);
}

class _AuthStringsZh extends AuthStrings {
  const _AuthStringsZh();

  static String _number(int value) =>
      NumberFormat.decimalPattern('zh').format(value);

  @override
  String get byPhone => '短信登录';
  @override
  String get byEmail => '邮箱登录';
  @override
  String get phone => '请输入手机号码';
  @override
  String get code => '请输入6位短信验证码';
  @override
  String get sendCode => '获取验证码';
  @override
  String get sending => '发送中';
  @override
  String get codeSent => '验证码已发送';
  @override
  String get email => '请输入邮箱';
  @override
  String get password => '请输入密码';
  @override
  String get nickname => '请输入用户昵称';
  @override
  String get confirmPassword => '请再次输入密码';
  @override
  String get loginByPhone => '短信登录';
  @override
  String get login => '登录';
  @override
  String get register => '注册';
  @override
  String get goRegister => '现在注册';
  @override
  String get goLogin => '已有账号登录';
  @override
  String get registerTitle => '用户注册';
  @override
  String get registered => '注册成功';
  @override
  String welcome(String brand) => '欢迎使用$brand';
  @override
  String get tagline => '登录后管理你的全部设备';
  @override
  String get callingCode => '国家和地区区号';
  @override
  String regionName(String region) =>
      const {
        'CN': '中国大陆',
        'HK': '中国香港',
        'MO': '中国澳门',
        'TW': '中国台湾',
        'US': '美国',
        'GB': '英国',
        'JP': '日本',
        'KR': '韩国',
        'SG': '新加坡',
        'AU': '澳大利亚',
        'DE': '德国',
        'FR': '法国',
      }[region] ??
      region;
  @override
  String get phoneInvalid => '请输入正确的手机号码';
  @override
  String get codeInvalid => '请输入6位短信验证码';
  @override
  String get emailInvalid => '请输入正确的邮箱';
  @override
  String get passwordRequired => '请输入密码';
  @override
  String get passwordLength => '密码长度须为8到64位';
  @override
  String get passwordMismatch => '两次输入的密码不一致';
  @override
  String get nicknameRequired => '请输入用户昵称';
  @override
  String get agreeRequired => '请阅读并勾选协议';
  @override
  String get sessionExpired => '登录已过期，请重新登录';
  @override
  String get fillDemo => '填入演示账号';
  @override
  String get noMethods => '暂时无法登录，请稍后再试';
  @override
  String resendIn(int seconds) => '${_number(seconds)}秒后重发';
  @override
  String smsDevHint(String code, String phone) =>
      '验证码固定为 $code。$phone 已有两台示例设备，其他手机号会创建空账号。';
  @override
  String emailDevHint(String email, String password) =>
      '演示账号 $email，密码 $password。';
}

class _AuthStringsEn extends AuthStrings {
  const _AuthStringsEn();

  static String _number(int value) =>
      NumberFormat.decimalPattern('en').format(value);

  @override
  String get byPhone => 'Text message';
  @override
  String get byEmail => 'Email';
  @override
  String get phone => 'Phone number';
  @override
  String get code => '6-digit code';
  @override
  String get sendCode => 'Get code';
  @override
  String get sending => 'Sending';
  @override
  String get codeSent => 'Code sent';
  @override
  String get email => 'Email';
  @override
  String get password => 'Password';
  @override
  String get nickname => 'Nickname';
  @override
  String get confirmPassword => 'Password again';
  @override
  String get loginByPhone => 'Sign in with code';
  @override
  String get login => 'Sign in';
  @override
  String get register => 'Create account';
  @override
  String get goRegister => 'Register now';
  @override
  String get goLogin => 'I already have an account';
  @override
  String get registerTitle => 'Register';
  @override
  String get registered => 'Account created';
  @override
  String welcome(String brand) => 'Welcome to $brand';
  @override
  String get tagline => 'Sign in to manage all your devices';
  @override
  String get callingCode => 'Country or region code';
  @override
  String regionName(String region) =>
      const {
        'CN': 'Mainland China',
        'HK': 'Hong Kong',
        'MO': 'Macao',
        'TW': 'Taiwan',
        'US': 'United States',
        'GB': 'United Kingdom',
        'JP': 'Japan',
        'KR': 'South Korea',
        'SG': 'Singapore',
        'AU': 'Australia',
        'DE': 'Germany',
        'FR': 'France',
      }[region] ??
      region;
  @override
  String get phoneInvalid => 'Enter a valid phone number';
  @override
  String get codeInvalid => 'Enter the 6-digit code';
  @override
  String get emailInvalid => 'Enter a valid email address';
  @override
  String get passwordRequired => 'Enter your password';
  @override
  String get passwordLength => 'Use 8 to 64 characters';
  @override
  String get passwordMismatch => "The passwords don't match";
  @override
  String get nicknameRequired => 'Enter a nickname';
  @override
  String get agreeRequired => 'Read and accept the agreements first';
  @override
  String get sessionExpired => 'Your session has expired. Sign in again.';
  @override
  String get fillDemo => 'Fill in the demo account';
  @override
  String get noMethods =>
      "Signing in isn't available right now. Try again later.";
  @override
  String resendIn(int seconds) => 'Resend in ${_number(seconds)} s';
  @override
  String smsDevHint(String code, String phone) =>
      'The code is always $code. $phone has two sample devices; any other number starts empty.';
  @override
  String emailDevHint(String email, String password) =>
      'Demo account: $email, password $password.';
}
