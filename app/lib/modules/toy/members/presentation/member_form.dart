import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../../../core/api/api.dart';
import '../../../../core/brand/brand_controller.dart';
import '../../../../core/errors/error_messages.dart';
import '../../../../core/i18n/core_strings.dart';
import '../../../../core/theme/tokens.dart';
import '../../../../core/widgets/buttons.dart';
import '../../../../core/widgets/controls.dart';
import '../../../../core/widgets/inputs.dart';
import '../../../../core/widgets/overlays.dart';
import '../data/members_repository_provider.dart';
import '../members_strings.dart';

/// Adds a family member, or changes [member]. True when saved.
Future<bool> showMemberForm(BuildContext context, {Member? member}) async {
  final strings = MembersStrings.of(context);
  final saved = await showAppSheet<bool>(
    context,
    title: member == null ? strings.add : strings.editTitle,
    builder: (context) => _MemberForm(member),
  );
  return saved ?? false;
}

class _MemberForm extends ConsumerStatefulWidget {
  const _MemberForm(this.member);

  final Member? member;

  @override
  ConsumerState<_MemberForm> createState() => _MemberFormState();
}

class _MemberFormState extends ConsumerState<_MemberForm> {
  late final _name = TextEditingController(text: widget.member?.name ?? '');
  late MemberRole _role = widget.member?.role ?? MemberRole.child;
  bool _busy = false;
  FormError? _error;

  @override
  void dispose() {
    _name.dispose();
    super.dispose();
  }

  Future<void> _save() async {
    final name = _name.text.trim();
    if (name.isEmpty || _busy) return;
    final member = widget.member;
    final strings = MembersStrings.of(context);
    // A new role removes the voiceprint: consent was given for the other one.
    if (member != null &&
        member.role != _role &&
        member.voiceprint.state != VoiceprintState.none) {
      final confirmed = await showConfirmDialog(
        context,
        title: strings.roleChangeTitle,
        message: strings.roleChangeMessage,
      );
      if (!confirmed || !mounted) return;
    }
    final overlay = Overlay.of(context, rootOverlay: true);
    final repository = ref.read(membersRepositoryProvider);
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      if (member == null) {
        await repository.create(name: name, role: _role);
      } else {
        final renamed = name == member.name ? null : name;
        final role = _role == member.role ? null : _role;
        // The server refuses an empty change.
        if (renamed != null || role != null) {
          await repository.update(member.id, name: renamed, role: role);
        }
      }
      showMessageOn(overlay, strings.saved);
      if (mounted) Navigator.of(context).pop(true);
    } on ApiException catch (error) {
      if (!mounted) return;
      if (error.matches(ErrorCode.appFeatureDisabled)) {
        unawaited(ref.read(brandProvider.notifier).refresh());
      }
      setState(() {
        _busy = false;
        _error = (c) => error.code == ApiException.timeout
            ? CoreStrings.of(c).resultUncertain
            : errorMessage(c, error);
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final strings = MembersStrings.of(context);
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        LabeledField(
          label: strings.name,
          hint: strings.nameHint,
          controller: _name,
          maxLength: 16,
          enabled: !_busy,
          textInputAction: TextInputAction.done,
          onChanged: (_) => setState(() => _error = null),
        ),
        Padding(
          padding: const EdgeInsets.symmetric(
            horizontal: AppSpacing.note,
            vertical: AppSpacing.xs,
          ),
          child: Text(strings.nameHelp, style: context.text.small),
        ),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: AppSpacing.page),
          child: SegmentedControl<MemberRole>(
            segments: {
              MemberRole.child: strings.child,
              MemberRole.adult: strings.adult,
            },
            selected: _role,
            onChanged: (role) => setState(() => _role = role),
          ),
        ),
        FormErrorText(_error?.call(context)),
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: AppSpacing.page),
          child: AppButton(
            label: CoreStrings.of(context).save,
            busy: _busy,
            onPressed: _name.text.trim().isEmpty
                ? null
                : () => unawaited(_save()),
          ),
        ),
      ],
    );
  }
}
