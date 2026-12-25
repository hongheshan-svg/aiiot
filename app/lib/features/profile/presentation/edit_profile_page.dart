import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/avatar/avatar_picker.dart';
import '../../../core/avatar/avatar_strings.dart';
import '../../../core/errors/error_messages.dart';
import '../../../core/i18n/core_strings.dart';
import '../../../core/i18n/formats.dart';
import '../../../core/routing/app_paths.dart';
import '../../../core/session/session_store.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/uploads/image_uploader.dart';
import '../../../core/widgets/app_scaffold.dart';
import '../../../core/widgets/buttons.dart';
import '../../../core/widgets/cards.dart';
import '../../../core/widgets/inputs.dart';
import '../../../core/widgets/message_view.dart';
import '../../../core/widgets/overlays.dart';
import '../../auth/data/auth_service.dart';
import '../data/profile_repository_provider.dart';
import '../domain/account.dart';
import '../profile_strings.dart';
import 'profile_providers.dart';

/// The account: nickname and avatar, signing out and deleting the account.
class EditProfilePage extends ConsumerStatefulWidget {
  const EditProfilePage({super.key});

  @override
  ConsumerState<EditProfilePage> createState() => _EditProfilePageState();
}

class _EditProfilePageState extends ConsumerState<EditProfilePage> {
  /// The contract's limit of a nickname.
  static const _nicknameLimit = 32;

  late final _nickname = TextEditingController(
    text: ref.read(currentUserProvider)?.nickname,
  );

  Uint8List? _newAvatar;

  /// Where [_newAvatar] was uploaded, so that saving again does not repeat it.
  String? _uploadedUrl;
  bool _removeAvatar = false;
  bool _submitted = false;
  bool _busy = false;

  @override
  void dispose() {
    _nickname.dispose();
    super.dispose();
  }

  bool _dirty(User user) =>
      _newAvatar != null ||
      _removeAvatar ||
      _nickname.text.trim() != user.nickname;

  Future<void> _pickAvatar(User user) async {
    final choice = await pickAvatar(
      context,
      ref,
      removable:
          _newAvatar != null ||
          (!_removeAvatar && (user.avatarUrl ?? '').isNotEmpty),
    );
    if (!mounted || choice == null) return;
    setState(() {
      _uploadedUrl = null;
      switch (choice) {
        case NewAvatar(:final bytes):
          _newAvatar = bytes;
          _removeAvatar = false;
        case RemoveAvatar():
          _newAvatar = null;
          _removeAvatar = (user.avatarUrl ?? '').isNotEmpty;
      }
    });
  }

  Future<void> _save(User user) async {
    if (_busy) return;
    final nickname = _nickname.text.trim();
    setState(() => _submitted = true);
    if (nickname.isEmpty || !_dirty(user)) return;
    FocusScope.of(context).unfocus();
    setState(() => _busy = true);
    final strings = ProfileStrings.of(context);
    final core = CoreStrings.of(context);
    try {
      final picked = _newAvatar;
      if (picked != null) {
        _uploadedUrl ??= await ref
            .read(imageUploaderProvider)
            .upload(picked, fileName: 'avatar.png');
      }
      final saved = await ref
          .read(profileRepositoryProvider)
          .update(
            nickname: nickname == user.nickname ? null : nickname,
            avatarUrl: _removeAvatar ? '' : _uploadedUrl,
          );
      await ref.read(sessionStoreProvider).updateUser(saved);
      if (!mounted) return;
      setState(() {
        _nickname.text = saved.nickname;
        _newAvatar = null;
        _uploadedUrl = null;
        _removeAvatar = false;
      });
      showMessage(context, strings.saved);
    } on ApiException catch (error) {
      if (!mounted) return;
      showMessage(
        context,
        error.code == ApiException.timeout
            ? core.resultUncertain
            : errorMessage(context, error),
      );
      if (error.code == ApiException.timeout) ref.invalidate(profileProvider);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _confirmLeave() async {
    if (_busy) return;
    final strings = ProfileStrings.of(context);
    final discard = await showConfirmDialog(
      context,
      title: strings.discardTitle,
      message: strings.discardMessage,
      confirmLabel: strings.discard,
      destructive: true,
    );
    if (discard && mounted) {
      context.canPop() ? context.pop() : context.go(AppPaths.profile);
    }
  }

  Future<void> _signOut() async {
    final strings = ProfileStrings.of(context);
    if (await showConfirmDialog(context, title: strings.signOutTitle) &&
        mounted) {
      await ref.read(authServiceProvider).signOut();
    }
  }

  @override
  Widget build(BuildContext context) {
    final strings = ProfileStrings.of(context);
    final user = ref.watch(currentUserProvider);
    // A name changed elsewhere replaces the one not being edited.
    ref.listen(currentUserProvider, (previous, next) {
      if (next != null && _nickname.text == previous?.nickname) {
        _nickname.text = next.nickname;
      }
    });
    ref.watch(profileProvider);
    final dirty = user != null && _dirty(user);
    return PopScope(
      canPop: !dirty && !_busy,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop) unawaited(_confirmLeave());
      },
      child: AppScaffold(
        header: SubPageBar(title: strings.accountInfo),
        body: user == null ? const LoadingView() : _form(context, user),
      ),
    );
  }

  Widget _form(BuildContext context, User user) {
    final strings = ProfileStrings.of(context);
    final picked = _newAvatar;
    final phone = (user.phone ?? '').isNotEmpty;
    return ListView(
      keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
      padding: const EdgeInsets.only(bottom: AppSpacing.xxl),
      children: [
        const SizedBox(height: AppSpacing.s),
        Center(
          child: Column(
            children: [
              if (picked == null)
                UserAvatar(
                  url: _removeAvatar ? null : user.avatarUrl,
                  name: user.nickname,
                  size: 84,
                )
              else
                ClipOval(
                  child: Image.memory(
                    picked,
                    width: 84,
                    height: 84,
                    fit: BoxFit.cover,
                  ),
                ),
              TextLink(
                label: AvatarStrings.of(context).change,
                onPressed: _busy ? null : () => unawaited(_pickAvatar(user)),
              ),
            ],
          ),
        ),
        LabeledField(
          key: const Key('profile.nickname'),
          label: strings.nickname,
          hint: strings.nicknameHint,
          controller: _nickname,
          maxLength: _nicknameLimit,
          enabled: !_busy,
          textInputAction: TextInputAction.done,
          onChanged: (_) => setState(() {}),
          onSubmitted: (_) => unawaited(_save(user)),
        ),
        FormErrorText(
          _submitted && _nickname.text.trim().isEmpty
              ? strings.nicknameHint
              : null,
        ),
        GroupCard(
          dividerIndent: AppSpacing.ml,
          children: [
            ListRow(
              title: phone ? strings.phone : strings.email,
              value: phone ? maskedAccount(user) : null,
              // An address is read whole, so it gets the width of the row.
              subtitle: phone ? null : maskedAccount(user),
            ),
            ListRow(
              title: strings.created,
              value: AppFormats.of(context).date(user.createdAt),
            ),
          ],
        ),
        const SizedBox(height: AppSpacing.xxl),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: AppSpacing.page),
          child: Column(
            spacing: AppSpacing.xs,
            children: [
              AppButton(
                key: const Key('profile.save'),
                label: CoreStrings.of(context).save,
                busy: _busy,
                onPressed: () => unawaited(_save(user)),
              ),
              AppButton(
                key: const Key('profile.signOut'),
                label: strings.signOut,
                kind: AppButtonKind.dangerText,
                onPressed: _busy ? null : () => unawaited(_signOut()),
              ),
              AppButton(
                key: const Key('profile.delete'),
                label: strings.deleteAccount,
                kind: AppButtonKind.dangerText,
                onPressed: _busy
                    ? null
                    : () => unawaited(context.push(AppPaths.deleteAccount)),
              ),
            ],
          ),
        ),
      ],
    );
  }
}
