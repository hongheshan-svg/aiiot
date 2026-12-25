import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../brand/brand_config.dart';
import '../storage/key_value_store.dart';

/// Raise when the app's own summary of the terms changes materially.
const termsRevision = 1;

/// What the user consents to. The contract has no terms version, so a change of
/// either address (brands publish new versions under new ones) or of
/// [termsRevision] asks again.
String termsVersionOf(BrandConfig brand) =>
    '$termsRevision|${brand.termsUrl ?? ''}|${brand.privacyUrl ?? ''}';

/// The privacy consent given on this device. Until the current terms are
/// accepted the router shows only the consent page, so the app sends nothing
/// but the brand request.
class ConsentStore extends ChangeNotifier {
  ConsentStore(this._storage, {this._accepted});

  static const _key = 'aiiot.consent';

  final KeyValueStore _storage;
  String? _accepted;

  /// The version last accepted, or null if the user never consented.
  String? get accepted => _accepted;

  bool covers(String version) => _accepted == version;

  Future<void> restore() async {
    try {
      _accepted = await _storage.read(_key);
      notifyListeners();
    } catch (error) {
      // Unreadable: ask again.
      debugPrint('Ignoring the stored consent: ${error.runtimeType}');
    }
  }

  Future<void> accept(String version) async {
    _accepted = version;
    notifyListeners();
    try {
      await _storage.write(_key, version);
    } catch (error) {
      // Only costs asking again at the next launch.
      debugPrint('Could not store the consent: ${error.runtimeType}');
    }
  }
}

final consentStoreProvider = Provider<ConsentStore>((ref) {
  final store = ConsentStore(ref.watch(plainStoreProvider));
  ref.onDispose(store.dispose);
  return store;
});
