// The consent texts the app has, by kind, version and language. There is no
// legal text yet: a debug build shows a marked placeholder, and any other build
// offers neither consent.

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'domain/wake_repository.dart';

class WakeConsentTexts {
  const WakeConsentTexts({this.published = const {}, this.placeholder = true});

  /// The approved texts: (kind, version the server names, language).
  final Map<(WakeConsentKind, String, String), String> published;

  /// Stand in for a missing text. Only a debug build can, whatever this says.
  final bool placeholder;

  /// Null when this build has no text to show, so nothing can be agreed to.
  String? of(WakeConsentKind kind, String version, String language) {
    final text = published[(kind, version, language)];
    if (text != null) return text;
    // Constant, so the placeholder is not even part of a release build.
    if (kDebugMode && placeholder) {
      return language == 'zh'
          ? '【测试文案，非正式同意书】\n这里是开发版本的占位内容，只用来测试授权流程，'
                '不具有任何法律效力。正式的同意书由法务定稿后随版本发布。\n版本：$version'
          : '[Test text, not a real consent form]\nPlaceholder in a '
                'development build, only for trying the steps. It has no legal '
                'effect. The real form ships once it has been written and '
                'approved.\nVersion: $version';
    }
    return null;
  }
}

final wakeConsentTextsProvider = Provider<WakeConsentTexts>(
  (ref) => const WakeConsentTexts(),
);
