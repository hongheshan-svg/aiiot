import 'dart:async';

import 'package:aiiot_app/app/router.dart';
import 'package:aiiot_app/core/api/api.dart';
import 'package:aiiot_app/core/fake/fake_backend.dart';
import 'package:aiiot_app/core/fake/fake_seed.dart';
import 'package:aiiot_app/core/routing/app_paths.dart';
import 'package:aiiot_app/core/widgets/cards.dart';
import 'package:aiiot_app/core/widgets/controls.dart';
import 'package:aiiot_app/core/widgets/message_view.dart';
import 'package:aiiot_app/features/devices/devices_paths.dart';
import 'package:aiiot_app/modules/toy/toy_paths.dart';
import 'package:aiiot_app/modules/toy/wake/consent_texts.dart';
import 'package:aiiot_app/modules/toy/wake/data/fake_wake_repository.dart';
import 'package:aiiot_app/modules/toy/wake/data/wake_providers.dart';
import 'package:aiiot_app/modules/toy/wake/domain/wake_repository.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import '../../support/actions.dart';
import '../../support/harness.dart';

Finder byKey(String key) => find.byKey(ValueKey<String>(key));
final _check = byKey('wake.check');
final _recording = byKey('wake.recording');

void main() {
  const bear = FakeSeed.bearId;
  late Harness app;
  late FakeWakeStore store;

  FakeDevice device() => app.backend.accounts.values.first.device(bear);
  FakeToyWake toy() => store.toy(device());

  Future<void> open(
    WidgetTester tester, {
    String? at,
    Locale locale = const Locale('zh', 'CN'),
    bool release = false,
    void Function()? before,
  }) async {
    store = FakeWakeStore();
    app = Harness(
      locale: locale,
      overrides: [
        fakeWakeStoreProvider.overrideWithValue(store),
        if (release)
          wakeConsentTextsProvider.overrideWithValue(
            const WakeConsentTexts(placeholder: false),
          ),
      ],
    );
    await app.signIn();
    before?.call();
    await app.pumpApp(tester, at: at ?? ToyPaths.wake(bear));
  }

  Finder switchIn(Finder card) =>
      find.descendant(of: card, matching: find.byType(AppSwitch));
  bool on(WidgetTester tester, Finder card) =>
      tester.widget<AppSwitch>(switchIn(card)).value;
  Finder within(Finder card, Pattern text) =>
      find.descendant(of: card, matching: find.textContaining(text));

  /// The page's list builds what is near the screen only.
  Future<void> reveal(WidgetTester tester, Finder finder) async {
    if (finder.evaluate().isEmpty) {
      await tester.scrollUntilVisible(
        finder,
        200,
        scrollable: find.byType(Scrollable).first,
      );
    }
    await tester.ensureVisible(finder);
    await tester.pumpAndSettle();
  }

  Future<void> flip(WidgetTester tester, Finder card) async {
    await reveal(tester, card);
    await tap(tester, switchIn(card));
  }

  void member() => device().detail = device().detail.copyWith(
    bindingRole: BindingRole.member,
  );

  group('the toy’s page', () {
    testWidgets('leads to the wake word', (tester) async {
      await open(tester, at: AppPaths.device(bear));
      await reveal(tester, byKey('detail.wakeWord'));
      expect(within(byKey('detail.wakeWord'), '中'), findsOneWidget);
      await tap(tester, byKey('detail.wakeWord'));
      expect(app.location, ToyPaths.wake(bear));
      expect(find.text('你好小伴'), findsOneWidget);
    });

    testWidgets('has no row when the server offers none', (tester) async {
      await open(
        tester,
        at: AppPaths.device(bear),
        before: () => device().detail = device().detail.copyWith(
          product: device().detail.product.copyWith(capabilities: ['ota']),
        ),
      );
      expect(byKey('detail.wakeWord'), findsNothing);
      await app.goTo(tester, ToyPaths.wake(bear));
      expect(find.byType(MessageView), findsOneWidget);
      expect(_check, findsNothing);
    });
  });

  group('sensitivity', () {
    testWidgets('three levels, the default marked, and back to it', (
      tester,
    ) async {
      await open(tester);
      expect(find.text('中（默认）'), findsOneWidget);
      expect(byKey('wake.useDefault'), findsNothing);
      expect(byKey('wake.notApplied'), findsOneWidget);
      await tap(tester, byKey('wake.level.high'));
      expect(toy().chosen, 'high');
      expect(tester.widget<ListRow>(byKey('wake.level.high')).selected, isTrue);
      await reveal(tester, byKey('wake.useDefault'));
      await tap(tester, byKey('wake.useDefault'));
      expect(toy().chosen, isNull);
      await expireMessages(tester);
    });

    testWidgets('says nothing about updates once the toy takes it', (
      tester,
    ) async {
      await open(tester, before: () => store.applied = true);
      expect(byKey('wake.notApplied'), findsNothing);
    });

    testWidgets('a toy without a model has its own word', (tester) async {
      await open(tester, before: () => store.phrase = null);
      expect(find.text('玩具固件自带的唤醒词'), findsOneWidget);
    });

    testWidgets('a change that got no answer is said so', (tester) async {
      await open(tester);
      app.server.outage = const ApiException(ApiException.timeout);
      await tap(tester, byKey('wake.level.low'));
      app.server.outage = null;
      expect(toy().chosen, isNull);
      expect(find.textContaining('未收到保存结果'), findsOneWidget);
      await expireMessages(tester);
    });

    testWidgets('loading, then a failure that can be retried', (tester) async {
      await open(tester, at: AppPaths.devices);
      final release = Completer<void>();
      app.server.hold = release.future;
      app.container.read(routerProvider).go(ToyPaths.wake(bear));
      await tester.pump();
      await tester.pump(const Duration(seconds: 1));
      expect(find.byType(LoadingView), findsOneWidget);
      app.server.outage = const ApiException(ApiException.network);
      release.complete();
      await tester.pumpAndSettle();
      expect(find.byType(ErrorView), findsOneWidget);
      app.server
        ..outage = null
        ..hold = null;
      await tap(tester, find.text('重试'));
      expect(byKey('wake.phrase'), findsOneWidget);
    });
  });

  group('consents', () {
    testWidgets('are apart, off, and name what they do', (tester) async {
      await open(tester);
      await reveal(tester, _check);
      expect(on(tester, _check), isFalse);
      expect(within(_check, '演示语音服务'), findsOneWidget);
      expect(within(_check, '本平台不保存这段声音'), findsOneWidget);
      await reveal(tester, _recording);
      expect(on(tester, _recording), isFalse);
      expect(within(_recording, '目前保存了 0 条录音'), findsOneWidget);
      expect(within(_recording, '删除'), findsWidgets);
    });

    for (final (kind, name) in [
      (WakeConsentKind.check, 'the cloud check'),
      (WakeConsentKind.recording, 'recording'),
    ]) {
      testWidgets('$name: confirmed to turn on, one tap to turn off', (
        tester,
      ) async {
        final card = kind == WakeConsentKind.check ? _check : _recording;
        bool granted() => kind == WakeConsentKind.check
            ? toy().check != null
            : toy().recording != null;
        await open(tester);
        await flip(tester, card);
        expect(app.location, ToyPaths.wakeConsent(bear, kind.name));
        expect(find.textContaining('测试文案，非正式同意书'), findsOneWidget);
        expect(granted(), isFalse);
        await tap(tester, byKey('wake.decline'));
        expect(app.location, ToyPaths.wake(bear));
        expect(granted(), isFalse);

        await flip(tester, card);
        await tap(tester, byKey('wake.agree'));
        expect(app.location, ToyPaths.wake(bear));
        await reveal(tester, card);
        expect(on(tester, card), isTrue);
        expect(granted(), isTrue);
        // The other one is untouched.
        expect(toy().check == null || toy().recording == null, isTrue);

        if (kind == WakeConsentKind.recording) {
          toy().recordings.addAll(['demo-1', 'demo-1']);
        }
        await flip(tester, card);
        expect(find.byType(Dialog), findsNothing);
        expect(granted(), isFalse);
        expect(toy().recordings, isEmpty);
        expect(
          find.text(
            kind == WakeConsentKind.check ? '已关闭，唤醒时的声音不再发给服务商' : '已关闭，没有保存的录音',
          ),
          findsOneWidget,
        );
        await expireMessages(tester);
      });
    }

    testWidgets('turning recording off says how many were deleted', (
      tester,
    ) async {
      await open(
        tester,
        before: () => toy()
          ..recording = ('demo-1', false)
          ..recordings.addAll(['demo-1', 'demo-1', 'demo-1']),
      );
      await reveal(tester, _recording);
      expect(within(_recording, '目前保存了 3 条录音'), findsOneWidget);
      await flip(tester, _recording);
      expect(find.text('已关闭，删除了 3 条录音'), findsOneWidget);
      expect(within(_recording, '目前保存了 0 条录音'), findsOneWidget);
      await expireMessages(tester);
    });

    testWidgets('a new text: says so, asks again, earlier ones stay out', (
      tester,
    ) async {
      await open(
        tester,
        before: () {
          toy()
            ..recording = ('demo-1', false)
            ..recordings.addAll(['demo-1', 'demo-1']);
          store.recordingVersion = 'demo-2';
        },
      );
      await reveal(tester, _recording);
      expect(on(tester, _recording), isFalse);
      expect(within(_recording, '之前的同意不再有效'), findsOneWidget);
      expect(within(_recording, '2 条是按以前的说明录的'), findsOneWidget);
      await flip(tester, _recording);
      await reveal(tester, byKey('wake.include'));
      expect(tester.widget<RoundCheck>(byKey('wake.include')).value, isFalse);
      await tap(tester, byKey('wake.agree'));
      expect(toy().recording, ('demo-2', false));
      await reveal(tester, _recording);
      expect(within(_recording, '之前的同意不再有效'), findsNothing);
      expect(within(_recording, '2 条是按以前的说明录的'), findsOneWidget);
      await expireMessages(tester);
    });

    testWidgets('earlier recordings are included only when ticked', (
      tester,
    ) async {
      await open(
        tester,
        before: () {
          toy().recordings.add('demo-0');
        },
      );
      await flip(tester, _recording);
      await reveal(tester, byKey('wake.include'));
      await tap(tester, byKey('wake.include'));
      await tap(tester, byKey('wake.agree'));
      expect(toy().recording, ('demo-1', true));
      await expireMessages(tester);
    });

    testWidgets('leftovers can be deleted without agreeing again', (
      tester,
    ) async {
      await open(
        tester,
        before: () {
          toy().recordings.add('demo-1');
          store.recordingVersion = 'demo-2';
        },
      );
      await reveal(tester, byKey('wake.delete'));
      await tap(tester, byKey('wake.delete'));
      expect(toy().recordings, hasLength(1));
      await tap(tester, byKey('dialog.confirm'));
      expect(toy().recordings, isEmpty);
      expect(byKey('wake.delete'), findsNothing);
      await expireMessages(tester);
    });

    testWidgets('another provider: says why, on a page opened afresh', (
      tester,
    ) async {
      await open(
        tester,
        before: () {
          toy().check = ('demo-1', 'demo');
          store
            ..providerId = 'other'
            ..providerName = '另一家';
        },
      );
      await reveal(tester, _check);
      expect(on(tester, _check), isFalse);
      expect(within(_check, '语音服务商换了'), findsOneWidget);
      expect(within(_check, '请重新同意'), findsOneWidget);
      expect(within(_check, '另一家'), findsOneWidget);
      await flip(tester, _check);
      await tap(tester, byKey('wake.agree'));
      expect(toy().check, ('demo-1', 'other'));
      await reveal(tester, _check);
      expect(within(_check, '语音服务商换了'), findsNothing);
      await expireMessages(tester);
    });

    testWidgets('a new text for the check is the reason given', (tester) async {
      await open(
        tester,
        before: () {
          toy().check = ('demo-1', 'demo');
          store.checkVersion = 'demo-2';
        },
      );
      await reveal(tester, _check);
      expect(within(_check, '同意说明更新了'), findsOneWidget);
      expect(within(_check, '语音服务商换了'), findsNothing);
    });

    testWidgets('a lapsed check can be withdrawn, offered or not', (
      tester,
    ) async {
      await open(
        tester,
        before: () {
          toy().check = ('demo-1', 'demo');
          store
            ..providerId = null
            ..providerName = null;
        },
      );
      await reveal(tester, _check);
      expect(within(_check, '语音服务商换了'), findsOneWidget);
      expect(within(_check, '请重新同意'), findsNothing);
      await reveal(tester, byKey('wake.withdraw'));
      await tap(tester, byKey('wake.withdraw'));
      expect(toy().check, isNull);
      expect(_check, findsNothing);
      await expireMessages(tester);
    });

    testWidgets('a lapsed recording consent is told with nothing recorded', (
      tester,
    ) async {
      await open(
        tester,
        before: () {
          toy().recording = ('demo-1', false);
          store.recordingVersion = 'demo-2';
        },
      );
      await reveal(tester, _recording);
      expect(within(_recording, '之前的同意不再有效'), findsOneWidget);
    });

    testWidgets('says how many days recordings are kept', (tester) async {
      await open(tester, before: () => store.retentionDays = 30);
      await reveal(tester, _recording);
      expect(within(_recording, '每条录音保存 30 天'), findsOneWidget);
      await flip(tester, _recording);
      expect(find.textContaining('每条录音保存 30 天'), findsOneWidget);
    });

    testWidgets('a provider that changes under the reader is not agreed to', (
      tester,
    ) async {
      await open(tester);
      await flip(tester, _check);
      store
        ..providerId = 'other'
        ..providerName = '另一家';
      await tap(tester, byKey('wake.agree'));
      expect(toy().check, isNull);
      expect(find.text('语音服务商刚刚换了，请看过后再决定'), findsOneWidget);
      expect(find.textContaining('另一家'), findsOneWidget);
      expect(app.location, ToyPaths.wakeConsent(bear, 'check'));
      await tap(tester, byKey('wake.agree'));
      expect(toy().check, ('demo-1', 'other'));
      await expireMessages(tester);
    });

    testWidgets('a text that changes under the reader is not agreed to', (
      tester,
    ) async {
      await open(tester);
      await flip(tester, _check);
      store.checkVersion = 'demo-2';
      await tap(tester, byKey('wake.agree'));
      expect(toy().check, isNull);
      expect(find.text('说明刚刚更新了，请看过新的内容再决定'), findsOneWidget);
      expect(find.textContaining('demo-2'), findsOneWidget);
      expect(app.location, ToyPaths.wakeConsent(bear, 'check'));
      await expireMessages(tester);
    });

    testWidgets('what the server does not offer is not shown', (tester) async {
      await open(
        tester,
        before: () => store
          ..checkVersion = null
          ..recordingVersion = null,
      );
      await tester.drag(find.byType(ListView).first, const Offset(0, -900));
      await tester.pumpAndSettle();
      expect(_check, findsNothing);
      expect(_recording, findsNothing);
    });

    testWidgets('a product without the check shows recording only', (
      tester,
    ) async {
      await open(tester, before: () => store.productCheck = false);
      await reveal(tester, _recording);
      expect(_check, findsNothing);
    });

    testWidgets('a consent the product no longer uses can be withdrawn', (
      tester,
    ) async {
      await open(
        tester,
        before: () {
          toy().check = ('demo-1', 'demo');
          store.productCheck = false;
        },
      );
      await reveal(tester, _check);
      expect(within(_check, '现在没有在使用'), findsOneWidget);
      await flip(tester, _check);
      expect(toy().check, isNull);
      expect(_check, findsNothing);
      await expireMessages(tester);
    });

    testWidgets('without a real text neither is offered', (tester) async {
      await open(tester, release: true);
      await tester.drag(find.byType(ListView).first, const Offset(0, -900));
      await tester.pumpAndSettle();
      expect(_check, findsNothing);
      expect(_recording, findsNothing);
      expect(find.textContaining('测试文案'), findsNothing);
      await app.goTo(tester, ToyPaths.wakeConsent(bear, 'check'));
      expect(byKey('wake.agree'), findsNothing);
      expect(find.textContaining('测试文案'), findsNothing);
    });

    testWidgets('without a real text, what stands can still be turned off', (
      tester,
    ) async {
      await open(
        tester,
        release: true,
        before: () => toy()
          ..check = ('demo-1', 'demo')
          ..recording = ('demo-1', false),
      );
      await flip(tester, _check);
      expect(toy().check, isNull);
      expect(_check, findsNothing);
      await flip(tester, _recording);
      expect(toy().recording, isNull);
      expect(_recording, findsNothing);
      await expireMessages(tester);
    });

    testWidgets('a member reads the sensitivity and nothing else', (
      tester,
    ) async {
      await open(
        tester,
        before: () {
          member();
          toy()
            ..recording = ('demo-1', false)
            ..recordings.add('demo-1');
        },
      );
      expect(tester.widget<ListRow>(byKey('wake.level.high')).onTap, isNull);
      await reveal(tester, find.text('只有主人可以修改这些设置。'));
      expect(_check, findsNothing);
      expect(_recording, findsNothing);
      await app.goTo(tester, ToyPaths.wakeConsent(bear, 'recording'));
      expect(byKey('wake.agree'), findsNothing);
    });
  });

  group('removal mentions recordings', () {
    const note = '唤醒录音会一起删除';

    Future<void> unbindDialog(WidgetTester tester) async {
      await reveal(tester, byKey('info.unbind'));
      await tap(tester, byKey('info.unbind'));
    }

    testWidgets('unbinding, when there are some', (tester) async {
      await open(
        tester,
        at: DevicesPaths.info(bear),
        before: () => toy().recordings.addAll(['demo-1', 'demo-1']),
      );
      await unbindDialog(tester);
      expect(find.textContaining('2 条$note'), findsOneWidget);
    });

    testWidgets('unbinding says nothing when there are none', (tester) async {
      await open(tester, at: DevicesPaths.info(bear));
      await unbindDialog(tester);
      expect(find.byType(Dialog), findsOneWidget);
      expect(find.textContaining(note), findsNothing);
    });

    for (final kept in [true, false]) {
      testWidgets('deleting the account, recordings: $kept', (tester) async {
        await open(
          tester,
          at: AppPaths.deleteAccount,
          before: () {
            if (kept) toy().recordings.add('demo-1');
          },
        );
        expect(
          find.textContaining('保存的唤醒录音'),
          kept ? findsOneWidget : findsNothing,
        );
      });
    }
  });

  group('large text, both languages, screen readers', () {
    for (final (code, brightness) in [
      ('zh', Brightness.light),
      ('en', Brightness.dark),
    ]) {
      testWidgets('$code: nothing overflows, switches are named', (
        tester,
      ) async {
        tester.platformDispatcher.textScaleFactorTestValue = 2;
        tester.platformDispatcher.platformBrightnessTestValue = brightness;
        addTearDown(tester.platformDispatcher.clearAllTestValues);
        final semantics = tester.ensureSemantics();
        await open(
          tester,
          locale: Locale(code),
          before: () {
            toy().recordings.add('demo-0');
          },
        );
        final title = code == 'zh' ? '云端校验唤醒' : 'Check wake-ups in the cloud';
        await reveal(tester, _check);
        expect(
          tester.getSemantics(switchIn(_check)),
          isSemantics(
            label: title,
            hasToggledState: true,
            isToggled: false,
            isEnabled: true,
            hasTapAction: true,
          ),
        );
        await reveal(tester, _recording);
        await flip(tester, _recording);
        await reveal(tester, byKey('wake.include'));
        await reveal(tester, byKey('wake.agree'));
        expect(tester.takeException(), isNull);
        semantics.dispose();
      });
    }
  });
}
