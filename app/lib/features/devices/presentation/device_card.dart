import 'package:material_ui/material_ui.dart';

import '../../../core/api/api.dart';
import '../../../core/i18n/core_strings.dart';
import '../../../core/widgets/toy_avatar.dart';
import '../devices_strings.dart';

/// One device in the list.
class DeviceCard extends StatelessWidget {
  const DeviceCard({required this.device, required this.onTap, super.key});

  final Device device;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final strings = DevicesStrings.of(context);
    final awake = device.online && device.status == DeviceStatus.active;
    return Card(
      child: InkWell(
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.fromLTRB(16, 16, 12, 16),
          child: Row(
            children: [
              ToyAvatar(seed: device.id, awake: awake),
              const SizedBox(width: 16),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      device.name,
                      style: theme.textTheme.titleMedium,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                    ),
                    if (device.agent case final agent?)
                      Text(
                        strings.playing(agent.name),
                        style: theme.textTheme.bodyMedium?.copyWith(
                          color: colors.onSurfaceVariant,
                        ),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                      ),
                    const SizedBox(height: 6),
                    _Status(device: device, awake: awake),
                  ],
                ),
              ),
              Icon(Icons.chevron_right_rounded, color: colors.outline),
            ],
          ),
        ),
      ),
    );
  }
}

class _Status extends StatelessWidget {
  const _Status({required this.device, required this.awake});

  final Device device;
  final bool awake;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final strings = DevicesStrings.of(context);
    final lastSeen = device.lastSeenAt;
    final text = device.status == DeviceStatus.disabled
        ? strings.disabled
        : awake
        ? strings.online
        : lastSeen == null
        ? strings.offline
        : strings.offlineSince(relativeTime(context, lastSeen));
    return Row(
      children: [
        Container(
          width: 8,
          height: 8,
          decoration: BoxDecoration(
            shape: BoxShape.circle,
            color: awake ? colors.primary : colors.outlineVariant,
          ),
        ),
        const SizedBox(width: 8),
        Flexible(
          child: Text(
            text,
            style: theme.textTheme.labelLarge?.copyWith(
              color: awake ? colors.primary : colors.onSurfaceVariant,
            ),
            overflow: TextOverflow.ellipsis,
          ),
        ),
      ],
    );
  }
}
