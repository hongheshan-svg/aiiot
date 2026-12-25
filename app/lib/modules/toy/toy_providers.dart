import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/api/api.dart';
import '../../core/brand/brand_config.dart';
import '../../core/brand/brand_controller.dart';
import 'agents/data/agents_repository_provider.dart';

/// The name of the voice of an agent, or null when it is not among the voices
/// that can be used. A device only carries the agent's name.
final agentVoiceProvider = FutureProvider.autoDispose.family<String?, String>((
  ref,
  agentId,
) async {
  final agents = ref.watch(agentsRepositoryProvider);
  final cloning = ref.watch(
    brandProvider.select((brand) => brand.has(BrandFeature.voiceClone)),
  );
  final voiceId = (await agents.get(agentId)).voiceId;
  if (voiceId == null) return null;
  String? cursor;
  do {
    final page = await agents.voices(cursor: cursor);
    for (final voice in page.items) {
      if (voice.id == voiceId) {
        // The toy speaks with the default voice while cloning is off.
        return cloning || voice.kind != VoiceKind.cloned ? voice.name : null;
      }
    }
    cursor = page.nextCursor.isEmpty ? null : page.nextCursor;
  } while (cursor != null);
  return null;
});
