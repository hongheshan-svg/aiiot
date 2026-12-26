// What the app does about pushes while it runs: registering, following taps,
// and the banner for one arriving in front.

import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../core/api/api.dart';
import '../core/brand/brand_controller.dart';
import '../core/consent/consent_store.dart';
import '../core/preferences/app_preferences.dart';
import '../core/push/push_gateway.dart';
import '../core/push/push_target.dart';
import '../core/routing/app_paths.dart';
import '../core/routing/feature_routes.dart';
import '../core/session/session_store.dart';
import '../core/widgets/overlays.dart';
import '../features/alarms/presentation/alarms_controller.dart';
import '../features/devices/data/devices_repository_provider.dart';
import '../features/devices/data/owned_devices.dart';
import '../features/devices/presentation/device_controllers.dart';
import '../features/devices/presentation/devices_controller.dart';
import '../features/push/data/push_providers.dart';
import '../features/push/data/push_registrar.dart';
import '../features/push/presentation/push_banner.dart';
import '../features/push/push_strings.dart';
import 'router.dart';

class PushHost extends ConsumerStatefulWidget {
  const PushHost({required this.child, super.key});

  final Widget child;

  @override
  ConsumerState<PushHost> createState() => _PushHostState();
}

class _PushHostState extends ConsumerState<PushHost>
    with WidgetsBindingObserver {
  static const _bannerTime = Duration(seconds: 8);

  final _subscriptions = <StreamSubscription<Object?>>[];
  late final SessionStore _session = ref.read(sessionStoreProvider);
  late final ConsentStore _consent = ref.read(consentStoreProvider);

  /// A tapped push that waits for a session, with the account the phone was
  /// registered for when it was tapped.
  (PushTarget, String?)? _pending;

  PushTarget? _banner;
  Timer? _bannerTimer;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    final gateway = ref.read(pushGatewayProvider);
    _subscriptions
      ..add(gateway.tokenChanges.listen((_) => _sync()))
      ..add(gateway.opened.listen(_tapped))
      ..add(gateway.received.listen(_received));
    _session.addListener(_changed);
    _consent.addListener(_changed);
    ref.listenManual(effectiveLocaleProvider, (_, _) => _sync());
    // After the first frame, when the router is on screen.
    WidgetsBinding.instance.addPostFrameCallback((_) async {
      _sync();
      final launch = await gateway.takeLaunchPush();
      if (launch != null && mounted) await _tapped(launch);
    });
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _session.removeListener(_changed);
    _consent.removeListener(_changed);
    for (final subscription in _subscriptions) {
      unawaited(subscription.cancel());
    }
    _bannerTimer?.cancel();
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state != AppLifecycleState.resumed) return;
    // The permission or the time zone may have changed outside.
    unawaited(ref.read(pushPermissionProvider.notifier).refresh());
    _sync();
  }

  void _sync() => unawaited(ref.read(pushRegistrarProvider).sync());

  void _changed() {
    if (_session.current == null) _closeBanner();
    _sync();
    unawaited(_follow());
  }

  Future<void> _tapped(PushData data) async {
    final target = PushTarget.parse(data);
    if (target == null) return;
    final owner = await ref.read(pushRegistrarProvider).owner();
    if (!mounted) return;
    _pending = (target, owner);
    await _follow();
  }

  /// Opens the pending push, once, if the one signed in is who it was for.
  Future<void> _follow() async {
    final pending = _pending;
    final user = _session.current?.user.id;
    if (pending == null ||
        user == null ||
        !_consent.covers(termsVersionOf(ref.read(brandProvider)))) {
      return;
    }
    _pending = null;
    final (target, owner) = pending;
    if (owner != null && owner != user) return;
    final device = target.deviceId;
    var gone = false;
    if (device != null) {
      try {
        await ref.read(devicesRepositoryProvider).get(device);
      } on ApiException catch (error) {
        // The session turned out to be over: wait for the next one.
        if (_session.current == null) {
          _pending = pending;
          return;
        }
        // Otherwise the page shows the failure and offers to retry.
        gone = error.matches(ErrorCode.deviceNotFound);
      }
    }
    if (!mounted || _session.current?.user.id != user) return;
    _closeBanner();
    final router = ref.read(routerProvider);
    if (gone) {
      router.go(AppPaths.devices);
      final overlay = rootNavigatorKey.currentState?.overlay;
      final context = rootNavigatorKey.currentContext;
      if (overlay != null && context != null && context.mounted) {
        showMessageOn(overlay, PushStrings.of(context).deviceGone);
      }
      return;
    }
    _refreshLists(device);
    router.go(
      device == null
          ? AppPaths.alarmList(alarm: target.alarmId)
          : AppPaths.deviceAlarms(device, alarm: target.alarmId),
    );
  }

  void _refreshLists(String? device) {
    ref.invalidate(alarmsProvider);
    ref.invalidate(devicesControllerProvider);
    ref.invalidate(ownedDevicesProvider);
    if (device != null) ref.invalidate(deviceProvider(device));
  }

  void _received(PushData data) {
    final target = PushTarget.parse(data);
    if (target == null || _session.current == null) return;
    _refreshLists(target.deviceId);
    _bannerTimer?.cancel();
    setState(() => _banner = target);
    // A screen reader user needs the time it takes to get there.
    if (!MediaQuery.accessibleNavigationOf(context)) {
      _bannerTimer = Timer(_bannerTime, _closeBanner);
    }
  }

  void _closeBanner() {
    _bannerTimer?.cancel();
    if (mounted && _banner != null) setState(() => _banner = null);
  }

  Future<void> _openBanner(PushTarget target) async {
    _closeBanner();
    _pending = (target, _session.current?.user.id);
    await _follow();
  }

  @override
  Widget build(BuildContext context) {
    final banner = _banner;
    return Stack(
      children: [
        widget.child,
        if (banner != null)
          Positioned(
            left: 0,
            right: 0,
            top: 0,
            child: Material(
              type: MaterialType.transparency,
              child: PushBanner(
                kind: banner.kind,
                onOpen: () => unawaited(_openBanner(banner)),
                onClose: _closeBanner,
              ),
            ),
          ),
      ],
    );
  }
}
