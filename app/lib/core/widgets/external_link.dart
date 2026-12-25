import 'package:flutter/foundation.dart';
import 'package:url_launcher/url_launcher.dart';

/// Opens a brand's web page in the in-app browser. Does nothing for a missing
/// or non-web address.
Future<void> openWebPage(String? url) async {
  final uri = url == null ? null : Uri.tryParse(url);
  if (uri == null || !(uri.isScheme('https') || uri.isScheme('http'))) return;
  try {
    await launchUrl(uri, mode: LaunchMode.inAppBrowserView);
  } on Exception catch (error) {
    debugPrint('Could not open the page: $error');
  }
}
