import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/theme/tokens.dart';
import '../../../core/widgets/app_icons.dart';
import '../../../core/widgets/cards.dart';
import '../devices_strings.dart';

/// One device in the grid of the home page.
class DeviceCard extends StatelessWidget {
  const DeviceCard({required this.device, required this.onTap, super.key});

  final Device device;
  final VoidCallback onTap;

  /// Online and usable; everything else is drawn greyed out.
  bool get awake => device.online && device.status == DeviceStatus.active;

  @override
  Widget build(BuildContext context) {
    final colors = context.colors;
    final text = context.text;
    final strings = DevicesStrings.of(context);
    final status = device.status == DeviceStatus.disabled
        ? strings.disabled
        : device.status == DeviceStatus.inactive
        ? strings.inactive
        : device.online
        ? strings.online
        : strings.offline;
    return MergeSemantics(
      child: AppCard(
        margin: EdgeInsets.zero,
        padding: const EdgeInsets.all(AppSpacing.ml),
        radius: AppRadii.device,
        color: awake ? null : colors.glass(0.5),
        shadow: awake,
        onTap: onTap,
        child: ConstrainedBox(
          // 132 with the padding.
          constraints: const BoxConstraints(minHeight: 104),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              IconCircle(
                AppIcons.sparkle,
                tone: awake ? IconTone.purple : IconTone.gray,
                size: AppSizes.cardCircle,
              ),
              const SizedBox(height: AppSpacing.ml),
              Text(
                device.name,
                style: awake
                    ? text.cardName
                    : text.cardName.copyWith(color: colors.muted),
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
              ),
              ConstrainedBox(
                constraints: const BoxConstraints(minHeight: 28),
                child: Align(
                  alignment: AlignmentDirectional.centerStart,
                  heightFactor: 1,
                  child: Text(
                    status,
                    style: awake ? text.value : text.body,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
