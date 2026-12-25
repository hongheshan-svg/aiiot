import 'dart:async';
import 'dart:typed_data';
import 'dart:ui' as ui;

import 'package:aiiot_app/core/audio/audio_engine.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

/// Records what was played; a clip ends when the test says so.
class FakeAudioEngine implements AudioEngine {
  final List<Uri> loaded = [];
  final _progress = StreamController<double>.broadcast();
  Completer<void>? _playing;
  Completer<void>? loading;
  bool failToLoad = false;
  bool disposed = false;
  int stops = 0;

  /// Makes [load] wait until [loading] is completed.
  bool holdLoading = false;

  bool get playing => _playing != null;

  @override
  Future<void> load(Uri source) async {
    // Replacing a clip ends the previous play().
    finish();
    loaded.add(source);
    if (failToLoad) throw StateError('cannot load');
    if (holdLoading) await (loading = Completer()).future;
  }

  @override
  Future<void> play() => (_playing = Completer()).future;

  void advance(double to) => _progress.add(to);

  void finish() {
    _playing?.complete();
    _playing = null;
  }

  @override
  Future<void> stop() async {
    stops++;
    finish();
  }

  @override
  Stream<double> get progress => _progress.stream;

  @override
  Future<void> dispose() async => disposed = true;
}

/// A small real picture for the crop page.
Future<Uint8List> samplePicture(WidgetTester tester) async {
  return (await tester.runAsync(() async {
    final recorder = ui.PictureRecorder();
    Canvas(recorder).drawRect(
      const Rect.fromLTWH(0, 0, 80, 40),
      Paint()..color = const Color(0xFF336699),
    );
    final image = await recorder.endRecording().toImage(80, 40);
    final data = await image.toByteData(format: ui.ImageByteFormat.png);
    return data!.buffer.asUint8List();
  }))!;
}

/// Lets work done outside the test's clock (image decoding) finish.
Future<void> settleImages(WidgetTester tester) async {
  for (var i = 0; i < 5; i++) {
    await tester.runAsync(
      () => Future<void>.delayed(const Duration(milliseconds: 40)),
    );
    await tester.pump(const Duration(milliseconds: 300));
  }
}
