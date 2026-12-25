import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../../core/api/api.dart';
import '../data/voices_repository_provider.dart';

/// The list of "my voices", kept up to date while voices are being made.
class MyVoicesController extends AsyncNotifier<List<Voice>> {
  @override
  Future<List<Voice>> build() =>
      readClonedVoices(ref.watch(voicesRepositoryProvider));

  /// Reloads, keeping what is shown and throwing when that fails.
  Future<void> refresh() async {
    final voices = await readClonedVoices(ref.read(voicesRepositoryProvider));
    if (ref.mounted) state = AsyncData(voices);
  }

  /// Asks after each voice in training. A failure waits for the next round.
  Future<void> poll() async {
    final repository = ref.read(voicesRepositoryProvider);
    final training = [
      for (final voice in state.value ?? const <Voice>[])
        if (voice.status == VoiceStatus.training) voice.id,
    ];
    for (final id in training) {
      Voice? next;
      try {
        next = await repository.get(id);
      } on ApiException catch (error) {
        if (!error.matches(ErrorCode.voiceNotFound)) continue;
      }
      if (!ref.mounted) return;
      state = AsyncData([
        for (final voice in state.value ?? const <Voice>[])
          if (voice.id != id) voice else ?next,
      ]);
    }
  }
}

final myVoicesProvider =
    AsyncNotifierProvider.autoDispose<MyVoicesController, List<Voice>>(
      MyVoicesController.new,
    );
