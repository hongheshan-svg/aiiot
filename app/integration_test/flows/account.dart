// Consent, signing up and in, the account and the settings.

import 'package:aiiot_app/core/api/api.dart';
import 'package:aiiot_app/core/brand/brand_config.dart';
import 'package:aiiot_app/core/brand/brand_controller.dart';
import 'package:aiiot_app/core/errors/error_messages.dart';
import 'package:aiiot_app/core/preferences/app_preferences.dart';
import 'package:aiiot_app/core/routing/app_paths.dart';
import 'package:aiiot_app/core/session/session_store.dart';
import 'package:aiiot_app/core/widgets/cards.dart';
import 'package:aiiot_app/features/auth/auth_strings.dart';
import 'package:aiiot_app/features/auth/data/auth_service.dart';
import 'package:aiiot_app/features/profile/data/profile_repository_provider.dart';
import 'package:aiiot_app/features/profile/profile_strings.dart';
import 'package:aiiot_app/modules/toy/wake/wake_strings.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import '../support/robot.dart';

const email = 'phone-suite@example.com';
const password = 'phone-suite-password';
const nickname = 'Parent';

/// Obviously invented; the server only writes the code to its outbox.
const phone = '13800000000';

Future<void> signingIn(Robot r) async {
  await r.flow('first start: brand loaded, consent asked', () async {
    await r.see(byKey('consent.agree'));
    // What only this server's brand says.
    await r.until('the brand of the server', () {
      final brand = r.app.read(brandProvider);
      return brand.has(BrandFeature.customAgents) &&
          brand.phoneCallingCodes.length == 1;
    });
    await r.shot('consent');
    await r.tapKey('consent.decline');
    await r.gone(byKey('consent.decline'));
    await r.shot('consent-declined');
    // Back returns to the terms.
    await r.back();
    await r.see(byKey('consent.decline'));
    await r.tapKey('consent.agree');
    await r.at(AppPaths.login);
    await r.shot('login-sms');
    await r.tapKey('segment.emailLogin');
    await r.see(byKey('login.email'));
    await r.shot('login-email');
  });

  await r.flow('register by e-mail', () async {
    await r.tapKey('segment.emailLogin');
    await r.tapKey('login.register');
    await r.at(AppPaths.register);
    await r.tapKey('register.submit');
    expect(r.formError, AuthStrings.of(r.context).agreeRequired);
    await r.type('register.email', email);
    // The phone refuses screenshots once a later field of this form has the
    // keyboard.
    await r.shot('register-keyboard');
    await r.type('register.nickname', nickname);
    await r.type('register.password', password);
    await r.type('register.confirm', 'something else');
    await r.closeKeyboard();
    await r.tapKey('agreement');
    await r.tapKey('register.submit');
    expect(r.formError, AuthStrings.of(r.context).passwordMismatch);
    await r.type('register.confirm', password);
    await r.closeKeyboard();
    await r.shot('register');
    await r.tapKey('register.submit');
    await r.at(AppPaths.devices);
    await r.see(byKey('devices.add'));
    await r.shot('home-empty');
  });

  await r.flow('sign out and in again by e-mail', () async {
    await _signOut(r);
    await _signInByEmail(r, wrongFirst: true);
  });

  await r.flow('sign in by SMS with the development code', () async {
    await _signOut(r);
    await r.tapKey('segment.smsLogin');
    await r.type('login.phone', phone);
    await r.closeKeyboard();
    await _agree(r);
    await r.tapKey('login.sendCode');
    final code = await r.until(
      'the code in the development outbox',
      () => r.helper.smsCode('+86$phone'),
    );
    await r.type('login.code', code == '000000' ? '111111' : '000000');
    await r.shot('login-sms-keyboard');
    await r.closeKeyboard();
    await r.tapKey('login.smsSubmit');
    await r.until('the refusal', () => r.formError != null);
    expect(
      r.formError,
      errorMessage(
        r.context,
        ApiException.known(ErrorCode.authInvalidCode, 400),
      ),
    );
    await r.type('login.code', code);
    await r.closeKeyboard();
    await r.tapKey('login.smsSubmit');
    await r.at(AppPaths.devices);
    expect(r.app.read(sessionStoreProvider).current!.user.phone, '+86$phone');
    // The rest of the suite uses the e-mail account.
    await _signOut(r);
    await _signInByEmail(r);
  });
}

Future<void> _agree(Robot r) async {
  final checkbox = byKey('agreement');
  await r.reveal(checkbox);
  await r.tap(checkbox);
}

Future<void> _openAccount(Robot r) async {
  await r.tapKey('tab.${AppPaths.profile}');
  await r.at(AppPaths.profile);
  await r.tapKey('profile.account');
  await r.at(AppPaths.editProfile);
}

Future<void> _signOut(Robot r) async {
  await _openAccount(r);
  await r.tapKey('profile.signOut');
  await r.tapKey('dialog.confirm');
  await r.at(AppPaths.login);
  expect(r.app.read(sessionStoreProvider).current, isNull);
}

Future<void> _signInByEmail(Robot r, {bool wrongFirst = false}) async {
  await r.tapKey('segment.emailLogin');
  await r.type('login.email', email);
  if (wrongFirst) await r.shot('login-keyboard');
  await r.type('login.password', wrongFirst ? 'not the password' : password);
  await r.closeKeyboard();
  await _agree(r);
  await r.tapKey('login.submit');
  if (wrongFirst) {
    await r.until('the refusal', () => r.formError != null);
    expect(
      r.formError,
      errorMessage(
        r.context,
        ApiException.known(ErrorCode.authInvalidCredentials, 401),
      ),
    );
    await r.type('login.password', password);
    await r.closeKeyboard();
    await r.tapKey('login.submit');
  }
  await r.at(AppPaths.devices);
  await r.see(byKey('devices.add'));
}

Future<void> sessionRestored(Robot r) async {
  await r.flow('the session survives a restart', () async {
    await r.see(byKey('devices.add'));
    expect(r.location, AppPaths.devices);
    expect(byKey('consent.agree'), findsNothing);
    expect(r.app.read(sessionStoreProvider).current?.user.email, email);
  });
}

Future<void> settings(Robot r) async {
  Future<String?> serverLocale() async =>
      (await r.app.read(profileRepositoryProvider).get()).locale;

  await r.flow('settings: language on screen and on the server', () async {
    await r.tapKey('tab.${AppPaths.profile}');
    await r.see(byKey('profile.account'));
    await r.shot('profile');
    await r.tapKey('profile.settings');
    await r.at(AppPaths.settings);
    await r.shot('settings');
    await r.tapKey('settings.language.en');
    await r.seeText('System default');
    expect(ProfileStrings.of(r.context).followSystem, 'System default');
    await r.until(
      'the server to learn English',
      () async => await serverLocale() == 'en',
    );
    await r.back();
    await r.at(AppPaths.profile);
    await r.tapKey('profile.settings');
    await r.tapKey('settings.language.zh');
    await r.until(
      'the server to learn Chinese',
      () async => await serverLocale() == 'zh-CN',
    );
    await r.tapKey('settings.language.system');
    await r.until(
      'the choice to be forgotten',
      () => r.app.read(appPreferencesProvider).languageCode == null,
    );
    await r.back();
    await r.at(AppPaths.profile);
  });

  // The app has no switch of its own: the brand says to follow the system.
  await r.flow('dark mode follows the system', () async {
    Brightness brightness() => Theme.of(r.context).brightness;
    expect(brightness(), Brightness.light);
    r.tester.platformDispatcher.platformBrightnessTestValue = Brightness.dark;
    await r.until('the dark theme', () => brightness() == Brightness.dark);
    r.tester.platformDispatcher.platformBrightnessTestValue = Brightness.light;
    await r.until('the light theme', () => brightness() == Brightness.light);
  });

  await r.flow('account: nickname, unsaved changes, back', () async {
    await _openAccount(r);
    await r.shot('account');
    await r.type('profile.nickname', '小满妈妈');
    await r.back();
    // Leaving would lose the change.
    await r.see(byKey('dialog.confirm'));
    await r.shot('account-discard');
    await r.tapKey('dialog.cancel');
    await r.tapKey('profile.save');
    await r.until(
      'the new name on the server',
      () async =>
          (await r.app.read(profileRepositoryProvider).get()).nickname ==
          '小满妈妈',
    );
    await r.back();
    await r.at(AppPaths.profile);
    await r.see(find.widgetWithText(AppCard, '小满妈妈'));
    await r.tapKey('tab.${AppPaths.devices}');
    await r.see(find.textContaining('小满妈妈'));
  });
}

Future<void> deletingAccount(Robot r) async {
  await r.flow('delete the account', () async {
    await _openAccount(r);
    await r.tapKey('profile.delete');
    await r.at(AppPaths.deleteAccount);
    // One toy still has a recording, see the wake word flows.
    await r.reveal(
      find.textContaining(WakeStrings.of(r.context).accountRecordings),
    );
    await r.shot('delete-account');
    await r.type('delete.account', 'someone@example.com');
    expect(r.formError, ProfileStrings.of(r.context).mismatch);
    await r.type('delete.account', email);
    await r.shot('delete-account-keyboard');
    await r.closeKeyboard();
    await r.tapKey('delete.understood');
    await r.tapKey('delete.confirm');
    await r.see(byKey('dialog.confirm'));
    await r.shot('delete-account-confirm');
    await r.tapKey('dialog.confirm');
    await r.at(AppPaths.login);
    expect(r.app.read(sessionStoreProvider).current, isNull);
    await expectLater(
      r.app
          .read(authServiceProvider)
          .loginWithEmail(email: email, password: password),
      throwsA(
        isA<ApiException>().having(
          (e) => e.code,
          'code',
          ErrorCode.authInvalidCredentials.toJson(),
        ),
      ),
    );
  });
}
