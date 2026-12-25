import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/i18n/core_strings.dart';
import '../../../core/modules/device_look.dart';
import '../../../core/modules/device_strings.dart';
import '../../../core/modules/module_guard.dart';
import '../../../core/modules/module_registry.dart';
import '../../../core/modules/product_module.dart';
import '../../../core/modules/property_rows.dart';
import '../../../core/routing/app_paths.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_icons.dart';
import '../../../core/widgets/app_scaffold.dart';
import '../../../core/widgets/cards.dart';
import '../../../core/widgets/message_view.dart';
import '../../../core/widgets/overlays.dart';
import '../../../core/widgets/refresh_on_return.dart';
import '../devices_paths.dart';
import 'device_controllers.dart';
import 'device_words.dart';
import 'service_tile.dart';

/// One device: its state and what can be adjusted. What it shows below the
/// title bar is its module's; reading, writing and confirming are done here.
class DeviceDetailPage extends ConsumerStatefulWidget {
  const DeviceDetailPage(this.deviceId, {super.key});

  final String deviceId;

  @override
  ConsumerState<DeviceDetailPage> createState() => _DeviceDetailPageState();
}

class _DeviceDetailPageState extends ConsumerState<DeviceDetailPage> {
  /// How long after a change the device's answer is looked for.
  static const _followInterval = Duration(seconds: 3);
  static const _followTimes = 10;

  /// The values being sent, shown until the answer is in.
  final Map<String, Object> _sending = {};

  /// Values the device did not take, until the property changes again.
  final Map<String, Object> _refused = {};

  Timer? _follow;
  int _followed = 0;

  /// What is shown is from before a reload that failed.
  bool _stale = false;

  String get _id => widget.deviceId;

  @override
  void dispose() {
    _follow?.cancel();
    super.dispose();
  }

  ProductModule _module(DeviceDetail device) =>
      ref.read(moduleRegistryProvider).of(device.display.module);

  DeviceStrings get _strings =>
      deviceStrings(context, ref, ref.read(deviceProvider(_id)).value);

  Future<void> _refresh({bool quiet = false}) async {
    try {
      final device = ref.read(deviceProvider(_id)).value;
      await Future.wait([
        ref.read(deviceProvider(_id).notifier).refresh(),
        ref.read(shadowProvider(_id).notifier).refresh(),
        // Only adds a word to one row, which has the version to fall back on:
        // its failure does not make the page stale.
        // Asked for whatever the device: a module decides where it shows.
        if (device != null)
          ref
              .read(firmwareProvider(_id).notifier)
              .refresh()
              .onError<ApiException>((_, _) {}),
        if (device != null) _module(device).refreshDevice(ref, _id),
      ]);
      if (mounted) setState(() => _stale = false);
    } on ApiException catch (error) {
      if (!mounted) return;
      setState(() => _stale = true);
      if (!quiet) showError(context, error);
    }
  }

  /// Asks first where the product says so.
  Future<void> _change(ThingProperty property, Object value) async {
    final device = ref.read(deviceProvider(_id)).value;
    if (property.confirm == true && device != null) {
      final strings = _strings;
      if (!await showConfirmDialog(
            context,
            title: strings.confirmWrite(
              property.name,
              formatValue(context, strings, property, value),
            ),
            message: strings.confirmWriteMessage(device.name),
            confirmLabel: strings.confirm,
          ) ||
          !mounted) {
        return;
      }
    }
    await _set(property.id, value);
  }

  Future<void> _set(String property, Object value) async {
    final overlay = Overlay.of(context, rootOverlay: true);
    final uncertain = CoreStrings.of(context).resultUncertain;
    final shadow = ref.read(shadowProvider(_id).notifier);
    setState(() {
      _sending[property] = value;
      _refused.remove(property);
    });
    _followed = 0;
    try {
      await shadow.set(property, value);
      if (mounted) {
        final answer = ref.read(shadowProvider(_id)).value;
        // Given up, or neither on its way nor there: the device did not take
        // it.
        if (answer != null &&
            !answer.desired.containsKey(property) &&
            (answer.failed?.containsKey(property) == true ||
                answer.reported[property] != value)) {
          _notApplied(property, value);
        }
      }
    } on ApiException catch (error) {
      if (mounted) {
        final unsure =
            error.code == ApiException.timeout ||
            error.code == ApiException.network;
        unsure
            ? showMessageOn(overlay, uncertain)
            : showDeviceError(context, _strings, error);
        // Show what the server has, not what was asked for.
        await _refresh(quiet: true);
      }
    } finally {
      if (mounted) setState(() => _sending.remove(property));
    }
  }

  void _notApplied(String property, Object value) {
    setState(() => _refused[property] = value);
    showMessage(
      context,
      _reason(_strings, ref.read(shadowProvider(_id)).value, property),
    );
  }

  /// Why [property] was not applied, as far as the server says.
  String _reason(DeviceStrings strings, DeviceShadow? shadow, String property) {
    final code = shadow?.failed?[property]?.code;
    return code == null ? strings.notApplied : strings.failure(code);
  }

  /// A value that was on its way and is gone without the device reporting it.
  void _onShadow(
    AsyncValue<DeviceShadow>? previous,
    AsyncValue<DeviceShadow> next,
  ) {
    final before = previous?.value;
    final now = next.value;
    if (now == null) return;
    _refused.removeWhere(
      (key, value) =>
          now.reported[key] == value || now.desired.containsKey(key),
    );
    for (final MapEntry(:key, :value)
        in before?.desired.entries ?? const <MapEntry<String, Object?>>[]) {
      if (value != null &&
          !_sending.containsKey(key) &&
          !now.desired.containsKey(key) &&
          (now.failed?.containsKey(key) == true ||
              now.reported[key] != value)) {
        _notApplied(key, value);
      }
    }
  }

  /// Looks again for a while when something is still to come from an online
  /// device: a value on its way, or the first report after it connected.
  void _followUp(DeviceShadow? shadow, {required bool awake}) {
    final waiting =
        awake &&
        shadow != null &&
        (shadow.desired.isNotEmpty || shadow.reported.isEmpty);
    if (!waiting) {
      _follow?.cancel();
      _follow = null;
    } else if (_follow == null && _followed < _followTimes) {
      _follow = Timer.periodic(_followInterval, (timer) {
        if (++_followed >= _followTimes) {
          timer.cancel();
          _follow = null;
        }
        unawaited(
          ref
              .read(shadowProvider(_id).notifier)
              .refresh()
              .onError<ApiException>((_, _) {}),
        );
      });
    }
  }

  void _more(DeviceStrings strings) {
    final router = GoRouter.of(context);
    // A page opened on top, such as that of a device behind a gateway, opens
    // its own pages on top as well.
    final pushed = router.state.matchedLocation != AppPaths.device(_id);
    unawaited(
      showAppSheet<void>(
        context,
        title: strings.more,
        builder: (context) => ListRow(
          key: const Key('detail.deviceInfo'),
          title: strings.deviceInfo,
          icon: AppIcons.info,
          tone: IconTone.gray,
          onTap: () {
            Navigator.of(context).pop();
            pushed
                ? unawaited(router.push<void>(DevicesPaths.info(_id)))
                : router.go(DevicesPaths.info(_id));
          },
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final device = ref.watch(deviceProvider(_id));
    final shadow = ref.watch(shadowProvider(_id));
    // An error replaces the content; a reload keeps it.
    final detail = device.hasError ? null : device.value;
    final strings = deviceStrings(context, ref, detail);
    final module = ref.watch(moduleRegistryProvider).of(detail?.display.module);
    final awake =
        detail != null && isAwake(online: detail.online, status: detail.status);
    ref.listen(shadowProvider(_id), _onShadow);
    _followUp(shadow.value, awake: awake);
    final page = detail == null
        ? null
        : DevicePageData(
            device: detail,
            shadow: shadow.value,
            shadowFailed: shadow.hasError && !shadow.hasValue,
            awake: awake,
            strings: strings,
            row: (property) => _row(detail, shadow.value, strings, property),
          );
    return RefreshOnReturn(
      path: AppPaths.device(_id),
      onReturn: () {
        if (detail != null) unawaited(_refresh(quiet: true));
      },
      child: AppScaffold(
        halo: page == null ? AppHalo.violet : module.halo(awake: awake),
        header: SubPageBar(
          title: detail?.name ?? strings.detailTitle,
          subtitle: page == null ? null : _subtitle(module, page),
          onMore: detail == null ? null : () => _more(strings),
        ),
        body: switch (device) {
          AsyncValue(:final error?, isLoading: false) => ErrorView(
            message:
                error is ApiException && error.matches(ErrorCode.deviceNotFound)
                ? strings.detailNotFound
                : null,
            onRetry: () => ref.invalidate(deviceProvider(_id)),
          ),
          _ when page != null => _content(module, page),
          _ => const LoadingView(),
        },
      ),
    );
  }

  String _subtitle(ProductModule module, DevicePageData page) {
    final device = page.device;
    String? detail;
    try {
      detail = module.statusDetail(context, page);
    } catch (error, stack) {
      FlutterError.reportError(
        FlutterErrorDetails(exception: error, stack: stack),
      );
    }
    return [
      statusText(page.strings, online: device.online, status: device.status),
      ?detail,
    ].join(' · ');
  }

  Widget _row(
    DeviceDetail device,
    DeviceShadow? values,
    DeviceStrings strings,
    ThingProperty property,
  ) {
    final desired = values?.desired[property.id];
    final sending = _sending[property.id];
    final writable =
        device.status != DeviceStatus.disabled &&
        values != null &&
        sending == null;
    return PropertyRow(
      key: ValueKey('property.${property.id}'),
      property: property,
      strings: strings,
      // The exact number matters where a change has to be confirmed.
      showAmount: property.confirm == true,
      value: sending ?? desired ?? values?.reported[property.id],
      note: sending != null
          ? strings.sending
          : desired != null
          ? (device.online ? strings.waitingToConfirm : strings.appliesLater)
          : values?.failed?.containsKey(property.id) == true ||
                _refused.containsKey(property.id)
          ? _reason(strings, values, property.id)
          : null,
      onChanged: writable
          ? (value) => unawaited(_change(property, value))
          : null,
    );
  }

  Widget _content(ProductModule module, DevicePageData page) {
    final device = page.device;
    final strings = page.strings;
    return AppRefresh(
      onRefresh: _refresh,
      child: ListView(
        physics: const AlwaysScrollableScrollPhysics(),
        padding: const EdgeInsets.only(bottom: AppSpacing.xxl),
        children: [
          if (_stale || page.shadowFailed)
            RetryBanner(onTap: () => unawaited(_refresh())),
          ModuleGuard(builder: (context) => module.deviceHeader(context, page)),
          if (device.status == DeviceStatus.disabled)
            _Note(strings.disabledNote),
          if (device.bindingRole != BindingRole.owner) _Note(strings.ownerOnly),
          const SizedBox(height: AppSpacing.l),
          ModuleGuard(builder: (context) => module.deviceBody(context, page)),
        ],
      ),
    );
  }
}

class _Note extends StatelessWidget {
  const _Note(this.message);

  final String message;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.fromLTRB(
      AppSpacing.note,
      AppSpacing.xs,
      AppSpacing.note,
      0,
    ),
    child: Text(
      message,
      style: context.text.small,
      textAlign: TextAlign.center,
    ),
  );
}
