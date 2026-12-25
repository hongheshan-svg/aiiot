import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:image_picker/image_picker.dart';
import 'package:material_ui/material_ui.dart';

import '../storage/key_value_store.dart';
import '../widgets/cards.dart';
import '../widgets/overlays.dart';
import 'avatar_crop_page.dart';
import 'avatar_strings.dart';

/// Reads one picture from the camera or the library; null when the user gave up.
typedef PhotoSourceReader = Future<Uint8List?> Function(ImageSource source);

/// Tests replace it.
final photoReaderProvider = Provider<PhotoSourceReader>(
  (ref) => (source) async {
    final file = await ImagePicker().pickImage(
      source: source,
      // Enough to zoom into, small enough to hold in memory.
      maxWidth: 2048,
      maxHeight: 2048,
      requestFullMetadata: false,
    );
    return file?.readAsBytes();
  },
);

/// What the user chose to do with a picture.
sealed class AvatarChoice {
  const AvatarChoice();
}

/// A new picture: a square PNG, to upload with `ImageUploader`.
class NewAvatar extends AvatarChoice {
  const NewAvatar(this.bytes);

  final Uint8List bytes;
}

class RemoveAvatar extends AvatarChoice {
  const RemoveAvatar();
}

enum _Action { camera, gallery, remove }

/// Asks where the picture comes from, says why access is needed the first time,
/// and lets the user crop it. Null when nothing was chosen.
Future<AvatarChoice?> pickAvatar(
  BuildContext context,
  WidgetRef ref, {
  bool removable = false,
}) async {
  final strings = AvatarStrings.of(context);
  final action = await showAppSheet<_Action>(
    context,
    title: strings.change,
    builder: (context) => Column(
      children: [
        ListRow(
          title: strings.takePhoto,
          onTap: () => Navigator.of(context).pop(_Action.camera),
        ),
        ListRow(
          title: strings.fromGallery,
          onTap: () => Navigator.of(context).pop(_Action.gallery),
        ),
        if (removable)
          ListRow(
            title: strings.remove,
            onTap: () => Navigator.of(context).pop(_Action.remove),
          ),
      ],
    ),
  );
  if (action == null || !context.mounted) return null;
  if (action == _Action.remove) return const RemoveAvatar();

  final store = ref.read(plainStoreProvider);
  final explained = 'aiiot.avatar.explained.${action.name}';
  if (await store.read(explained) == null) {
    if (!context.mounted) return null;
    final agreed = await showConfirmDialog(
      context,
      title: action == _Action.camera ? strings.takePhoto : strings.fromGallery,
      message: action == _Action.camera
          ? strings.cameraWhy
          : strings.galleryWhy,
      confirmLabel: strings.proceed,
    );
    if (!agreed) return null;
    await store.write(explained, '1');
  }
  if (!context.mounted) return null;

  final Uint8List? picked;
  try {
    picked = await ref.read(photoReaderProvider)(
      action == _Action.camera ? ImageSource.camera : ImageSource.gallery,
    );
  } on PlatformException catch (error) {
    debugPrint('Could not read a picture: ${error.code}');
    if (context.mounted) showMessage(context, strings.noAccess);
    return null;
  }
  if (picked == null || !context.mounted) return null;
  final cropped = await Navigator.of(context, rootNavigator: true)
      .push<Uint8List>(
        MaterialPageRoute(
          fullscreenDialog: true,
          builder: (_) => AvatarCropPage(picked!),
        ),
      );
  return cropped == null ? null : NewAvatar(cropped);
}
