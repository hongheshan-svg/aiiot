import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';
import 'package:mobile_scanner/mobile_scanner.dart';

import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_icons.dart';
import '../../../core/widgets/app_scaffold.dart';
import '../../../core/widgets/message_view.dart';
import '../devices_strings.dart';

/// Reads the code printed on a device with the camera; null when given up.
typedef CodeScanner = Future<String?> Function(BuildContext context);

/// Replaced in tests, which have no camera.
final codeScannerProvider = Provider<CodeScanner>(
  (ref) =>
      (context) => Navigator.of(
        context,
        rootNavigator: true,
      ).push<String>(MaterialPageRoute(builder: (_) => const _ScanPage())),
);

class _ScanPage extends StatefulWidget {
  const _ScanPage();

  @override
  State<_ScanPage> createState() => _ScanPageState();
}

class _ScanPageState extends State<_ScanPage> {
  bool _done = false;

  @override
  Widget build(BuildContext context) {
    final strings = DevicesStrings.of(context);
    return AppScaffold(
      header: SubPageBar(title: strings.scanTitle),
      body: Column(
        children: [
          Expanded(
            child: MobileScanner(
              onDetect: (capture) {
                final code = capture.barcodes.firstOrNull?.rawValue;
                if (_done || code == null) return;
                _done = true;
                Navigator.of(context).pop(code);
              },
              // No camera, or the app may not use it.
              errorBuilder: (context, error) => MessageView(
                icon: AppIcons.scan,
                message: strings.scanUnavailable,
              ),
            ),
          ),
          Padding(
            padding: const EdgeInsets.all(AppSpacing.page),
            child: Text(
              strings.scanHint,
              style: context.text.small,
              textAlign: TextAlign.center,
            ),
          ),
        ],
      ),
    );
  }
}
