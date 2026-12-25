import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/i18n/core_strings.dart';
import '../../../core/routing/app_paths.dart';
import '../../../core/session/session_store.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_scaffold.dart';
import '../../../core/widgets/buttons.dart';
import '../../../core/widgets/cards.dart';
import '../../../core/widgets/controls.dart';
import '../../../core/widgets/inputs.dart';
import '../../../core/widgets/message_view.dart';
import '../../../core/widgets/overlays.dart';
import '../../members/data/members_repository_provider.dart';
import '../../voices/data/voices_repository_provider.dart';
import '../data/profile_repository_provider.dart';
import '../domain/account.dart';
import '../profile_strings.dart';

/// Says what deleting the account does and, after two confirmations, does it.
class DeleteAccountPage extends ConsumerStatefulWidget {
  const DeleteAccountPage({super.key});

  @override
  ConsumerState<DeleteAccountPage> createState() => _DeleteAccountPageState();
}

class _DeleteAccountPageState extends ConsumerState<DeleteAccountPage> {
  final _account = TextEditingController();
  bool _understood = false;
  bool _busy = false;

  /// The request may or may not have deleted the account.
  bool _uncertain = false;

  @override
  void dispose() {
    _account.dispose();
    super.dispose();
  }

  /// Failures after which the server may still have done it.
  static bool _mayHaveHappened(ApiException error) =>
      error.code == ApiException.timeout ||
      error.code == ApiException.network ||
      error.code == ApiException.invalidResponse ||
      (error.status ?? 0) >= 500;

  Future<void> _delete() async {
    final strings = ProfileStrings.of(context);
    final confirmed = await showConfirmDialog(
      context,
      title: strings.finalTitle,
      message: strings.finalMessage,
      confirmLabel: strings.finalAction,
      destructive: true,
    );
    if (!confirmed || !mounted || _busy) return;
    setState(() => _busy = true);
    final overlay = Overlay.of(context, rootOverlay: true);
    final store = ref.read(sessionStoreProvider);
    try {
      await ref.read(profileRepositoryProvider).deleteAccount();
      showMessageOn(overlay, strings.deleted);
      // The router leads to sign-in.
      await store.end(SessionEnd.signedOut);
    } on ApiException catch (error) {
      if (!mounted) return;
      setState(() {
        _busy = false;
        _uncertain = _mayHaveHappened(error);
      });
      if (!_uncertain) showError(context, error);
    }
  }

  Future<void> _check() async {
    setState(() => _busy = true);
    final strings = ProfileStrings.of(context);
    final overlay = Overlay.of(context, rootOverlay: true);
    final store = ref.read(sessionStoreProvider);
    try {
      await ref.read(profileRepositoryProvider).get();
      if (!mounted) return;
      setState(() {
        _busy = false;
        _uncertain = false;
      });
      showMessage(context, strings.stillThere);
    } on ApiException catch (error) {
      if (error.status == 401) {
        // The token no longer names an account.
        showMessageOn(overlay, strings.deleted);
        await store.end(SessionEnd.signedOut);
        return;
      }
      if (!mounted) return;
      setState(() => _busy = false);
      showError(context, error);
    }
  }

  @override
  Widget build(BuildContext context) {
    final strings = ProfileStrings.of(context);
    final user = ref.watch(currentUserProvider);
    // Said only when there is something of the kind.
    final voiceData =
        (ref.watch(clonedVoicesProvider).value?.isNotEmpty ?? false) ||
        (ref.watch(membersProvider).value?.isNotEmpty ?? false);
    final matches = user != null && isAccountName(user, _account.text);
    final ready = matches && _understood && !_uncertain;
    return PopScope(
      canPop: !_busy,
      child: AppScaffold(
        header: SubPageBar(title: strings.deleteAccount),
        body: user == null
            ? const LoadingView()
            : ListView(
                keyboardDismissBehavior:
                    ScrollViewKeyboardDismissBehavior.onDrag,
                padding: const EdgeInsets.only(
                  top: AppSpacing.m,
                  bottom: AppSpacing.xxl,
                ),
                children: [
                  if (_uncertain) ...[
                    NoticeCard(
                      title: strings.deleteAccount,
                      message: strings.uncertain,
                      actionLabel: strings.check,
                      onAction: _busy ? null : () => unawaited(_check()),
                    ),
                    const SizedBox(height: AppSpacing.m),
                  ],
                  AppCard(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        Text(strings.noticeTitle, style: context.text.row),
                        const SizedBox(height: AppSpacing.m),
                        NumberedList([
                          ...strings.consequences,
                          if (voiceData) strings.voiceDataConsequence,
                        ], tone: IconTone.red),
                      ],
                    ),
                  ),
                  Padding(
                    padding: const EdgeInsets.fromLTRB(
                      AppSpacing.note,
                      AppSpacing.l,
                      AppSpacing.note,
                      0,
                    ),
                    child: Text(
                      strings.confirmAccount(accountName(user)),
                      style: context.text.regular,
                    ),
                  ),
                  LabeledField(
                    key: const Key('delete.account'),
                    label: strings.confirmAccountLabel,
                    controller: _account,
                    enabled: !_busy,
                    keyboardType: TextInputType.emailAddress,
                    textInputAction: TextInputAction.done,
                    onChanged: (_) => setState(() {}),
                  ),
                  FormErrorText(
                    _account.text.trim().isEmpty || matches
                        ? null
                        : strings.mismatch,
                  ),
                  Padding(
                    padding: const EdgeInsets.symmetric(
                      horizontal: AppSpacing.l,
                    ),
                    child: Row(
                      children: [
                        RoundCheck(
                          key: const Key('delete.understood'),
                          value: _understood,
                          semanticLabel: strings.understood,
                          onChanged: (value) =>
                              setState(() => _understood = value),
                        ),
                        const SizedBox(width: AppSpacing.xxs),
                        Expanded(
                          child: GestureDetector(
                            onTap: () =>
                                setState(() => _understood = !_understood),
                            child: ExcludeSemantics(
                              child: Text(
                                strings.understood,
                                style: context.text.regular,
                              ),
                            ),
                          ),
                        ),
                      ],
                    ),
                  ),
                ],
              ),
        bottom: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            AppButton(
              key: const Key('delete.confirm'),
              label: strings.confirmDelete,
              kind: AppButtonKind.dangerText,
              busy: _busy,
              onPressed: ready ? () => unawaited(_delete()) : null,
            ),
            AppButton(
              label: CoreStrings.of(context).cancel,
              kind: AppButtonKind.quiet,
              onPressed: _busy
                  ? null
                  : () => context.canPop()
                        ? context.pop()
                        : context.go(AppPaths.profile),
            ),
          ],
        ),
      ),
    );
  }
}
