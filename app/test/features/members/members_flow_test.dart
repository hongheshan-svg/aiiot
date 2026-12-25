import 'package:aiiot_app/core/api/api.dart';
import 'package:aiiot_app/core/brand/brand_config.dart';
import 'package:aiiot_app/core/fake/fake_backend.dart';
import 'package:aiiot_app/core/fake/fake_seed.dart';
import 'package:aiiot_app/core/routing/app_paths.dart';
import 'package:aiiot_app/core/widgets/app_scaffold.dart';
import 'package:aiiot_app/core/widgets/controls.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import '../../support/actions.dart';
import '../../support/harness.dart';
import '../../support/recorder.dart';

void main() {
  const child = FakeSeed.childMemberId;
  const adult = FakeSeed.adultMemberId;
  late Harness app;
  late RecordingKit kit;

  FakeAccount account() => app.backend.accounts.values.first;
  Member member(String id) => app.backend.member(account(), id);
  FakeDevice bear() => account().device(FakeSeed.bearId);

  Future<void> open(
    WidgetTester tester, {
    String at = AppPaths.members,
    BrandConfig? brand,
    void Function()? before,
  }) async {
    kit = RecordingKit();
    app = Harness(brand: brand ?? voiceBrand(), overrides: kit.overrides);
    await app.signIn();
    before?.call();
    await app.pumpApp(tester, at: at);
  }

  /// Reads all three sentences after consenting.
  Future<void> enrol(WidgetTester tester) async {
    await tap(tester, find.byType(RoundCheck));
    await tap(tester, button('同意并继续'));
    for (var sentence = 1; sentence <= 3; sentence++) {
      expect(find.text('第 $sentence / 3 句'), findsOneWidget);
      await tap(tester, button('开始录音'));
      await kit.speak(tester, 3);
      await tap(tester, button('读完了'));
    }
  }

  group('list', () {
    testWidgets('shows each member and their state', (tester) async {
      await open(tester);
      expect(find.text('小满'), findsOneWidget);
      expect(find.text('已录入'), findsOneWidget);
      expect(find.text('未录入'), findsOneWidget);
      expect(find.text('需要重录'), findsOneWidget);
      expect(find.text('认人可能出错，不能当密码用。'), findsOneWidget);
    });

    testWidgets('adds a member through the form', (tester) async {
      await open(tester);
      await tap(tester, button('添加家庭成员'));
      expect(enabled(tester, button('保存')), isFalse);
      await tester.enterText(find.byType(TextField), '  爸爸  ');
      await tester.pumpAndSettle();
      await tap(tester, find.text('大人').last);
      await tap(tester, button('保存'));
      expect(find.text('保存成功'), findsOneWidget);
      expect(account().members.last.name, '爸爸');
      expect(account().members.last.role, MemberRole.adult);
      await expireMessages(tester);
    });

    testWidgets('a refused name is explained in the form', (tester) async {
      await open(tester);
      await tap(tester, button('添加家庭成员'));
      await tester.enterText(find.byType(TextField), '违规');
      await tester.pumpAndSettle();
      await tap(tester, button('保存'));
      expect(find.text('这个称呼不适合孩子，请换一个'), findsOneWidget);
    });

    testWidgets('empty, and full', (tester) async {
      await open(tester, before: () => account().members.clear());
      expect(find.text('还没有家庭成员'), findsOneWidget);
      expect(button('添加家庭成员'), findsOneWidget);

      await open(
        tester,
        before: () {
          while (account().members.length < 10) {
            app.backend.createMember(
              account(),
              name: '成员${account().members.length}',
              role: MemberRole.child,
            );
          }
        },
      );
      await tester.drag(find.byType(ListView), const Offset(0, -600));
      await tester.pumpAndSettle();
      expect(find.text('成员数量已达上限'), findsOneWidget);
      expect(button('添加家庭成员'), findsNothing);
    });

    testWidgets('a failed load can be retried', (tester) async {
      await open(
        tester,
        before: () =>
            app.server.outage = const ApiException(ApiException.network),
      );
      expect(find.text('读取失败，请重试'), findsOneWidget);
      app.server.outage = null;
      await tap(tester, button('重试'));
      expect(find.text('小满'), findsOneWidget);
    });
  });

  group('member', () {
    testWidgets('edits, and warns before a new role drops the voice', (
      tester,
    ) async {
      await open(tester, at: AppPaths.member(child));
      expect(find.textContaining('同意并录入'), findsOneWidget);
      await tap(tester, link('修改'));
      await tap(tester, find.text('大人').last);
      await tap(tester, button('保存'));
      expect(find.text('改了之后要重新同意、重新录入声音。'), findsOneWidget);
      await tap(tester, confirm('确定'));
      expect(member(child).voiceprint.state, VoiceprintState.none);
      expect(find.text('录入声音'), findsOneWidget);
      await expireMessages(tester);
    });

    testWidgets('deleting the last voiceprint turns the lock off', (
      tester,
    ) async {
      await open(
        tester,
        at: AppPaths.member(child),
        before: () =>
            bear().detail = bear().detail.copyWith(voiceLock: VoiceLock.strict),
      );
      await tap(tester, button('删除声纹'));
      expect(find.textContaining('玩具会改为关闭'), findsOneWidget);
      await tap(tester, confirm('删除'));
      expect(find.text('声音已删除'), findsOneWidget);
      expect(find.text('未录入'), findsOneWidget);
      expect(bear().detail.voiceLock, VoiceLock.off);
      await expireMessages(tester);
    });

    testWidgets('deletes the member', (tester) async {
      await open(tester);
      await tap(tester, row('妈妈'));
      await tap(tester, link('删除这个家庭成员'));
      expect(find.text('称呼和声纹会一起删除，不能恢复。'), findsOneWidget);
      await tap(tester, confirm('删除'));
      expect(app.location, AppPaths.members);
      expect(find.text('已删除'), findsOneWidget);
      expect(find.text('妈妈'), findsNothing);
      await expireMessages(tester);
    });

    testWidgets('one deleted elsewhere is reported', (tester) async {
      await open(tester, at: AppPaths.member('gone'));
      expect(find.text('没有找到这个家庭成员'), findsOneWidget);
    });

    testWidgets('with the feature off only deleting is left', (tester) async {
      await open(
        tester,
        brand: voiceBrand(voiceprint: false),
        before: () => app.backend.voiceprint = false,
      );
      expect(button('添加家庭成员'), findsNothing);
      expect(find.textContaining('认人功能目前没有开放'), findsOneWidget);
      await tap(tester, row('小满'));
      expect(link('修改'), findsNothing);
      expect(find.text('重新录入声音'), findsNothing);
      await tap(tester, button('删除声纹'));
      await tap(tester, confirm('删除'));
      expect(member(child).voiceprint.state, VoiceprintState.none);
      await tap(tester, link('删除这个家庭成员'));
      await tap(tester, confirm('删除'));
      expect(app.location, AppPaths.members);
      expect(find.text('小满'), findsNothing);
      await expireMessages(tester);
    });
  });

  group('enrolment', () {
    testWidgets('asks for consent, then reads three sentences', (tester) async {
      await open(tester, at: AppPaths.member(adult));
      await tap(tester, row('录入声音'));
      expect(app.location, AppPaths.enrolMember(adult));
      expect(find.text('这份同意只针对：妈妈'), findsOneWidget);
      expect(enabled(tester, button('同意并继续')), isFalse);
      expect(kit.microphone.permissionRequests, 0);
      await enrol(tester);
      expect(find.text('录入完成'), findsOneWidget);
      expect(member(adult).voiceprint.state, VoiceprintState.enrolled);
      await tap(tester, button('完成'));
      expect(app.location, AppPaths.member(adult));
      expect(find.text('已录入'), findsOneWidget);
    });

    testWidgets('a child needs their guardian', (tester) async {
      await open(tester, at: AppPaths.enrolMember(child));
      await tester.drag(find.byType(ListView), const Offset(0, -600));
      await tester.pumpAndSettle();
      expect(find.textContaining('我是这个孩子的监护人'), findsOneWidget);
    });

    testWidgets('one sentence can be redone, and leaving asks', (tester) async {
      await open(tester, at: AppPaths.enrolMember(adult));
      await tap(tester, find.byType(RoundCheck));
      await tap(tester, button('同意并继续'));
      await tap(tester, button('开始录音'));
      await kit.speak(tester, 3);
      await tap(tester, link('重新录这一句'));
      expect(find.text('第 1 / 3 句'), findsOneWidget);
      await tap(tester, button('开始录音'));
      await kit.speak(tester, 3);
      await tap(tester, button('读完了'));
      await tap(tester, find.byType(BackCircleButton));
      expect(find.text('录好的句子会丢弃。'), findsOneWidget);
      await tap(tester, link('取消'));
      expect(find.text('第 2 / 3 句'), findsOneWidget);
      await tap(tester, find.byType(BackCircleButton));
      await tap(tester, confirm('退出'));
      expect(app.location, AppPaths.member(adult));
      await expireMessages(tester);
    });

    testWidgets('a sentence too long is dropped', (tester) async {
      await open(tester, at: AppPaths.enrolMember(adult));
      await tap(tester, find.byType(RoundCheck));
      await tap(tester, button('同意并继续'));
      await tap(tester, button('开始录音'));
      await kit.speak(tester, 11);
      expect(find.text('时间到了，请重新录'), findsOneWidget);
      expect(find.text('第 1 / 3 句'), findsOneWidget);
      await expireMessages(tester);
    });

    for (final (code, status, text) in [
      (ErrorCode.audioTooShort, 422, '录音太短了，请重新录'),
      (ErrorCode.audioTooLong, 422, '录音太长了，请重新录'),
      (ErrorCode.audioTooNoisy, 422, '周围太吵了，请换个安静的地方重录'),
      (ErrorCode.voiceprintSpeakerMismatch, 422, '听起来不像同一个人，请重录'),
      (ErrorCode.voiceprintTooSimilar, 422, '和已登记的家人声音太像，分不清'),
      (ErrorCode.voiceprintUnavailable, 503, '认人功能现在用不了，请稍后再试'),
      (ErrorCode.appFeatureDisabled, 403, '认人功能现在用不了，请稍后再试'),
      (ErrorCode.uploadTooLarge, 413, '文件太大了，超过了大小限制'),
      (ErrorCode.uploadUnsupportedType, 415, '这个文件格式不支持'),
      (ErrorCode.memberNotFound, 404, '没有找到这个家庭成员'),
      (ErrorCode.requestRateLimited, 429, '操作太频繁了，请稍等一会儿再试'),
    ]) {
      testWidgets('a refusal says why: ${code.toJson()}', (tester) async {
        await open(tester, at: AppPaths.enrolMember(adult));
        app.backend.enrolRefusal = ApiException.known(code, status);
        await enrol(tester);
        expect(find.text(text), findsOneWidget);
        expect(member(adult).voiceprint.state, VoiceprintState.none);
        // Consent is asked again.
        await tap(tester, button('重新录'));
        expect(find.text('这份同意只针对：妈妈'), findsOneWidget);
        expect(enabled(tester, button('同意并继续')), isFalse);
      });
    }

    testWidgets('no answer returns to the member', (tester) async {
      await open(tester, at: AppPaths.member(adult));
      await tap(tester, row('录入声音'));
      await tap(tester, find.byType(RoundCheck));
      await tap(tester, button('同意并继续'));
      for (var sentence = 1; sentence <= 3; sentence++) {
        await tap(tester, button('开始录音'));
        await kit.speak(tester, 3);
        if (sentence == 3) {
          app.server.outage = const ApiException(ApiException.timeout);
        }
        await tap(tester, button('读完了'));
      }
      expect(app.location, AppPaths.member(adult));
      expect(find.text('未收到保存结果，请刷新资料确认，勿重复提交'), findsOneWidget);
      await expireMessages(tester);
    });

    testWidgets('switched off, it cannot start', (tester) async {
      await open(
        tester,
        at: AppPaths.enrolMember(adult),
        brand: voiceBrand(voiceprint: false),
      );
      expect(find.text('认人功能现在用不了，请稍后再试'), findsOneWidget);
      expect(find.byType(FilledButton), findsNothing);
    });
  });
}
