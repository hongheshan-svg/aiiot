import 'package:flutter/widgets.dart';

import '../i18n/strings.dart';

/// Texts of choosing and cropping an avatar, for a user or a character.
abstract class AvatarStrings {
  const AvatarStrings();

  static const all = Strings<AvatarStrings>({
    'zh': _AvatarStringsZh(),
    'en': _AvatarStringsEn(),
  });

  static AvatarStrings of(BuildContext context) => all.of(context);

  String get change;
  String get takePhoto;
  String get fromGallery;
  String get remove;
  String get cameraWhy;
  String get galleryWhy;
  String get proceed;
  String get cropTitle;
  String get cropHelp;
  String get rotate;
  String get use;
  String get noAccess;
  String get unreadable;
}

class _AvatarStringsZh extends AvatarStrings {
  const _AvatarStringsZh();

  @override
  String get change => '更换头像';
  @override
  String get takePhoto => '拍照';
  @override
  String get fromGallery => '从手机相册选择';
  @override
  String get remove => '移除头像';
  @override
  String get cameraWhy => '接下来需要使用相机，只用于拍摄头像。';
  @override
  String get galleryWhy => '接下来需要访问相册，只读取你选中的那张图片。';
  @override
  String get proceed => '继续';
  @override
  String get cropTitle => '裁剪头像';
  @override
  String get cropHelp => '拖动和缩放，让想要的部分落在圆圈里';
  @override
  String get rotate => '旋转';
  @override
  String get use => '使用';
  @override
  String get noAccess => '没有权限访问相机或相册，请到系统设置里打开';
  @override
  String get unreadable => '这张图片读不出来，请换一张';
}

class _AvatarStringsEn extends AvatarStrings {
  const _AvatarStringsEn();

  @override
  String get change => 'Change picture';
  @override
  String get takePhoto => 'Take a photo';
  @override
  String get fromGallery => 'Choose from library';
  @override
  String get remove => 'Remove picture';
  @override
  String get cameraWhy =>
      'The camera is needed next, only to take this picture.';
  @override
  String get galleryWhy =>
      'Your photo library is needed next. Only the picture you choose is read.';
  @override
  String get proceed => 'Continue';
  @override
  String get cropTitle => 'Crop picture';
  @override
  String get cropHelp => 'Drag and pinch to fit the circle';
  @override
  String get rotate => 'Rotate';
  @override
  String get use => 'Use picture';
  @override
  String get noAccess =>
      'No access to the camera or photos. Allow it in the system settings.';
  @override
  String get unreadable => "That picture can't be read. Choose another.";
}
