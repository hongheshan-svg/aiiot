import 'package:flutter/widgets.dart';

import '../../core/i18n/strings.dart';

abstract class AuthStrings {
  const AuthStrings();

  static const all = Strings<AuthStrings>(
    zh: _AuthStringsZh(),
    en: _AuthStringsEn(),
  );

  static AuthStrings of(BuildContext context) => all.of(context);

  String get tagline;
  String get byPhone;
  String get byEmail;
  String get phone;
  String get code;
  String get sendCode;
  String get email;
  String get password;
  String get nickname;
  String get login;
  String get register;
  String get goRegister;
  String get registerTitle;
  String get passwordHelp;
  String get showPassword;
  String get hidePassword;
  String get phoneInvalid;
  String get codeInvalid;
  String get emailInvalid;
  String get passwordRequired;
  String get passwordTooShort;
  String get nicknameRequired;
  String get agreePrefix;
  String get terms;
  String get and;
  String get privacy;
  String get agreeRequired;
  String get sessionExpired;
  String get fillDemo;
  String get noMethods;
  String resendIn(int seconds);
  String codeSent(String phone);
  String smsDevHint(String code, String phone);
  String emailDevHint(String email, String password);
}

class _AuthStringsZh extends AuthStrings {
  const _AuthStringsZh();

  @override
  String get tagline => '会听、会说，陪孩子慢慢长大';
  @override
  String get byPhone => '手机号';
  @override
  String get byEmail => '邮箱';
  @override
  String get phone => '手机号';
  @override
  String get code => '验证码';
  @override
  String get sendCode => '获取验证码';
  @override
  String get email => '邮箱';
  @override
  String get password => '密码';
  @override
  String get nickname => '怎么称呼你';
  @override
  String get login => '登录';
  @override
  String get register => '注册';
  @override
  String get goRegister => '用邮箱注册新账号';
  @override
  String get registerTitle => '注册账号';
  @override
  String get passwordHelp => '至少 8 位';
  @override
  String get showPassword => '显示密码';
  @override
  String get hidePassword => '隐藏密码';
  @override
  String get phoneInvalid => '请输入正确的手机号';
  @override
  String get codeInvalid => '请输入 6 位验证码';
  @override
  String get emailInvalid => '请输入正确的邮箱';
  @override
  String get passwordRequired => '请输入密码';
  @override
  String get passwordTooShort => '密码至少 8 位';
  @override
  String get nicknameRequired => '请输入称呼';
  @override
  String get agreePrefix => '我已阅读并同意';
  @override
  String get terms => '《用户协议》';
  @override
  String get and => '和';
  @override
  String get privacy => '《隐私政策》';
  @override
  String get agreeRequired => '请先阅读并同意用户协议和隐私政策';
  @override
  String get sessionExpired => '登录已过期，请重新登录';
  @override
  String get fillDemo => '填入演示账号';
  @override
  String get noMethods => '暂时无法登录，请稍后再试';
  @override
  String resendIn(int seconds) => '$seconds 秒后重发';
  @override
  String codeSent(String phone) => '验证码已发送到 $phone';
  @override
  String smsDevHint(String code, String phone) =>
      '验证码固定为 $code。$phone 已有两个玩具，其他手机号会创建空账号。';
  @override
  String emailDevHint(String email, String password) =>
      '演示账号 $email，密码 $password。';
}

class _AuthStringsEn extends AuthStrings {
  const _AuthStringsEn();

  @override
  String get tagline => 'A good listener that grows with your child';
  @override
  String get byPhone => 'Phone';
  @override
  String get byEmail => 'Email';
  @override
  String get phone => 'Phone number';
  @override
  String get code => 'Code';
  @override
  String get sendCode => 'Get code';
  @override
  String get email => 'Email';
  @override
  String get password => 'Password';
  @override
  String get nickname => 'What should we call you?';
  @override
  String get login => 'Sign in';
  @override
  String get register => 'Create account';
  @override
  String get goRegister => 'Create an account with email';
  @override
  String get registerTitle => 'Create account';
  @override
  String get passwordHelp => 'At least 8 characters';
  @override
  String get showPassword => 'Show password';
  @override
  String get hidePassword => 'Hide password';
  @override
  String get phoneInvalid => 'Enter a valid phone number';
  @override
  String get codeInvalid => 'Enter the 6-digit code';
  @override
  String get emailInvalid => 'Enter a valid email address';
  @override
  String get passwordRequired => 'Enter your password';
  @override
  String get passwordTooShort => 'Use at least 8 characters';
  @override
  String get nicknameRequired => 'Enter a name';
  @override
  String get agreePrefix => 'I agree to the';
  @override
  String get terms => 'Terms of Service';
  @override
  String get and => 'and';
  @override
  String get privacy => 'Privacy Policy';
  @override
  String get agreeRequired =>
      'Agree to the Terms of Service and Privacy Policy first';
  @override
  String get sessionExpired => 'Your session has expired. Sign in again.';
  @override
  String get fillDemo => 'Fill in the demo account';
  @override
  String get noMethods =>
      "Signing in isn't available right now. Try again later.";
  @override
  String resendIn(int seconds) => 'Resend in $seconds s';
  @override
  String codeSent(String phone) => 'Code sent to $phone';
  @override
  String smsDevHint(String code, String phone) =>
      'The code is always $code. $phone has two toys; any other number starts empty.';
  @override
  String emailDevHint(String email, String password) =>
      'Demo account: $email, password $password.';
}
