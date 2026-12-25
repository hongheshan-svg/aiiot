import 'package:aiiot_app/core/audio/audio_engine.dart';
import 'package:aiiot_app/core/audio/clip_player.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

import 'support.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  late FakeAudioEngine engine;
  late ProviderContainer container;
  late ProviderSubscription<ClipState> watched;

  ClipPlayer player() => container.read(clipPlayerProvider.notifier);
  ClipState state() => container.read(clipPlayerProvider);
  final a = Uri.parse('https://cdn.test/a.mp3');
  final b = Uri.parse('https://cdn.test/b.mp3');

  setUp(() {
    engine = FakeAudioEngine();
    container = ProviderContainer(
      overrides: [audioEngineProvider.overrideWithValue(() => engine)],
    );
    addTearDown(container.dispose);
    watched = container.listen(clipPlayerProvider, (_, _) {});
  });

  test('loads, plays with progress and returns to idle at the end', () async {
    engine.holdLoading = true;
    final done = player().toggle('a', a);
    await pumpEventQueue();
    expect(state().status, ClipStatus.loading);

    engine.loading!.complete();
    await pumpEventQueue();
    expect(state().status, ClipStatus.playing);
    engine.advance(0.5);
    await pumpEventQueue();
    expect(state().progress, 0.5);

    engine.finish();
    expect(await done, isTrue);
    expect(state().id, isNull);
  });

  test('toggling again stops, and another clip replaces it', () async {
    final first = player().toggle('a', a);
    await pumpEventQueue();
    await player().toggle('a', a);
    expect(await first, isTrue);
    expect(state().id, isNull);

    final second = player().toggle('a', a);
    await pumpEventQueue();
    final third = player().toggle('b', b);
    await pumpEventQueue();
    expect(state().id, 'b');
    engine.finish();
    await Future.wait([second, third]);
  });

  test('a clip that cannot be loaded reports failure', () async {
    engine.failToLoad = true;
    expect(await player().toggle('a', a), isFalse);
    expect(state().status, ClipStatus.idle);
  });

  test('nobody watching ends playback', () async {
    final done = player().toggle('a', a);
    await pumpEventQueue();
    watched.close();
    await container.pump();
    expect(engine.disposed, isTrue);
    engine.finish();
    await done;
  });
}
