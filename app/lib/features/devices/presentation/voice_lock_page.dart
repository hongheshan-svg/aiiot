import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/brand/brand_config.dart';
import '../../../core/brand/brand_controller.dart';
import '../../../core/errors/error_messages.dart';
import '../../../core/i18n/core_strings.dart';
import '../../../core/i18n/formats.dart';
import '../../../core/routing/app_paths.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_icons.dart';
import '../../../core/widgets/app_scaffold.dart';
import '../../../core/widgets/cards.dart';
import '../../../core/widgets/message_view.dart';
import '../../../core/widgets/overlays.dart';
import '../../members/data/members_repository_provider.dart';
import '../data/devices_repository_provider.dart';
import '../devices_strings.dart';
import 'device_controllers.dart';

/// Whether a toy answers only people whose voice it knows.
class VoiceLockPage extends ConsumerStatefulWidget {
  const VoiceLockPage(this.deviceId, {super.key});

  final String deviceId;

  @override
  ConsumerState<VoiceLockPage> createState() => _VoiceLockPageState();
}

class _VoiceLockPageState extends ConsumerState<VoiceLockPage> {
  /// The choice being saved.
  VoiceLock? _saving;

  String get _id => widget.deviceId;

  Future<void> _reload() async {
    try {
      ref.invalidate(membersProvider);
      await ref.read(deviceProvider(_id).notifier).refresh();
    } on ApiException catch (error) {
      if (mounted) showError(context, error);
    }
  }

  Future<void> _choose(VoiceLock current, VoiceLock next) async {
    if (next == current || _saving != null) return;
    final strings = DevicesStrings.of(context);
    final uncertain = CoreStrings.of(context).resultUncertain;
    if (next == VoiceLock.strict) {
      final confirmed = await showConfirmDialog(
        context,
        title: strings.strictTitle,
        message: strings.strictMessage,
        confirmLabel: strings.strictConfirm,
        stacked: true,
      );
      if (!confirmed || !mounted) return;
    }
    final overlay = Overlay.of(context, rootOverlay: true);
    final repository = ref.read(devicesRepositoryProvider);
    setState(() => _saving = next);
    try {
      await repository.update(_id, voiceLock: next);
      showMessageOn(overlay, strings.saved);
    } on ApiException catch (error) {
      if (mounted) {
        if (error.matches(ErrorCode.appFeatureDisabled)) {
          unawaited(ref.read(brandProvider.notifier).refresh());
        }
        showMessage(
          context,
          error.code == ApiException.timeout
              ? uncertain
              : errorMessage(context, error),
        );
      }
    }
    // Shows what the server has now, whatever happened.
    if (mounted) await _reload();
    if (mounted) setState(() => _saving = null);
  }

  Future<void> _openMembers() async {
    await context.push<Object?>(AppPaths.members);
    // Deleting the last voiceprint also turns the lock off.
    if (mounted) await _reload();
  }

  @override
  Widget build(BuildContext context) {
    final strings = DevicesStrings.of(context);
    final enabled = ref.watch(brandProvider).has(BrandFeature.voiceprint);
    final device = ref.watch(deviceProvider(_id));
    final members = ref.watch(membersProvider);
    final Widget body;
    if (!enabled) {
      body = MessageView(icon: AppIcons.shield, message: strings.lockOff);
    } else if (device.hasValue && members.hasValue) {
      body = _content(device.value!, members.value!);
    } else if ((device.hasError && !device.isLoading) ||
        (members.hasError && !members.isLoading)) {
      body = ErrorView(
        onRetry: () {
          ref.invalidate(deviceProvider(_id));
          ref.invalidate(membersProvider);
        },
      );
    } else {
      body = const LoadingView();
    }
    return AppScaffold(
      header: SubPageBar(title: strings.voiceLock),
      body: body,
    );
  }

  Widget _content(DeviceDetail device, List<Member> members) {
    final strings = DevicesStrings.of(context);
    final current = device.voiceLock;
    final owner = device.bindingRole == BindingRole.owner;
    final enrolled = members.where(isEnrolled).length;

    Widget row(VoiceLock value, String title, String help) {
      // Only "off" can be chosen while no voice is enrolled.
      final usable = owner && (value == VoiceLock.off || enrolled > 0);
      return ListRow(
        key: ValueKey(value.toJson()),
        title: title,
        subtitle: help,
        titleColor: usable || value == current ? null : context.colors.faint,
        selected: value == (_saving ?? current),
        onTap: usable && _saving == null
            ? () => unawaited(_choose(current, value))
            : null,
      );
    }

    Widget note(String message) => Padding(
      padding: const EdgeInsets.symmetric(
        horizontal: AppSpacing.note,
        vertical: AppSpacing.s,
      ),
      child: Text(message, style: context.text.small),
    );

    return AppRefresh(
      onRefresh: _reload,
      child: ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        padding: const EdgeInsets.only(bottom: AppSpacing.xxl),
        children: [
          note(strings.lockIntro),
          GroupCard(
            dividerIndent: AppSpacing.ml,
            children: [
              row(VoiceLock.off, strings.lockOffName, strings.lockOffHelp),
              row(VoiceLock.soft, strings.lockSoftName, strings.lockSoftHelp),
              row(
                VoiceLock.strict,
                strings.lockStrictName,
                strings.lockStrictHelp,
              ),
            ],
          ),
          if (enrolled == 0) note(strings.lockNeedsVoice),
          if (!owner) note(strings.ownerOnly),
          const SizedBox(height: AppSpacing.m),
          NoticeCard(
            title: strings.strictWarningTitle,
            message: strings.strictWarning,
          ),
          const SizedBox(height: AppSpacing.m),
          GroupCard(
            children: [
              ListRow(
                icon: AppIcons.user,
                title: strings.familyMembers,
                value: strings.enrolledCount(
                  AppFormats.of(context).number(enrolled),
                ),
                onTap: () => unawaited(_openMembers()),
              ),
            ],
          ),
        ],
      ),
    );
  }
}
