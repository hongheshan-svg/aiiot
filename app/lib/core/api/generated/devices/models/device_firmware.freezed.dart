// GENERATED CODE - DO NOT MODIFY BY HAND
// coverage:ignore-file
// ignore_for_file: type=lint, type=warning, deprecated_member_use, deprecated_member_use_from_same_package
// ignore_for_file: unused_element, deprecated_member_use, deprecated_member_use_from_same_package, use_function_type_syntax_for_parameters, unnecessary_const, avoid_init_to_null, invalid_override_different_default_values_named, prefer_expression_function_bodies, annotate_overrides, invalid_annotation_target, unnecessary_question_mark

part of 'device_firmware.dart';

// **************************************************************************
// FreezedGenerator
// **************************************************************************

// GENERATED CODE - DO NOT MODIFY BY HAND
// dart format off
T _$identity<T>(T value) => value;
/// @nodoc
mixin _$DeviceFirmware {


/// Create a copy of DeviceFirmware
/// with the given fields replaced by the non-null parameter values.
@JsonKey(includeFromJson: false, includeToJson: false)
@pragma('vm:prefer-inline')
$DeviceFirmwareCopyWith<DeviceFirmware> get copyWith => _$DeviceFirmwareCopyWithImpl<DeviceFirmware>(this as DeviceFirmware, _$identity);



@override
bool operator ==(Object other) {
  final _this = this as DeviceFirmware;
  return identical(this, other) || (other.runtimeType == runtimeType&&other is DeviceFirmware&&(identical(other.currentVersion, _this.currentVersion) || other.currentVersion == _this.currentVersion)&&(identical(other.available, _this.available) || other.available == _this.available)&&(identical(other.upgradeStatus, _this.upgradeStatus) || other.upgradeStatus == _this.upgradeStatus)&&(identical(other.upgradeReason, _this.upgradeReason) || other.upgradeReason == _this.upgradeReason)&&const DeepCollectionEquality().equals(other.additionalProperties, _this.additionalProperties));
}


@override
int get hashCode {
  final _this = this as DeviceFirmware;
  return Object.hash(runtimeType,_this.currentVersion,_this.available,_this.upgradeStatus,_this.upgradeReason,const DeepCollectionEquality().hash(_this.additionalProperties));
}

@override
String toString() {
  final _this = this as DeviceFirmware;
  return 'DeviceFirmware(currentVersion: ${_this.currentVersion}, available: ${_this.available}, upgradeStatus: ${_this.upgradeStatus}, upgradeReason: ${_this.upgradeReason}, additionalProperties: ${_this.additionalProperties})';
}


}

/// @nodoc
abstract mixin class $DeviceFirmwareCopyWith<$Res>  {
  factory $DeviceFirmwareCopyWith(DeviceFirmware value, $Res Function(DeviceFirmware) _then) = _$DeviceFirmwareCopyWithImpl;
@useResult
$Res call({
@JsonKey(name: "current_version", includeIfNull: false) String? currentVersion,@JsonKey(includeIfNull: false) FirmwareRelease? available,@JsonKey(name: "upgrade_status", includeIfNull: false, fromJson: DeviceFirmware._read_upgradeStatus, toJson: DeviceFirmware._write_upgradeStatus) FirmwareUpgradeStatus? upgradeStatus,@JsonKey(name: "upgrade_reason", includeIfNull: false) String? upgradeReason,@JsonKey(readValue: DeviceFirmware._extras, fromJson: DeviceFirmware._readExtras, includeToJson: false) Map<String, Object?> additionalProperties
});


$FirmwareReleaseCopyWith<$Res>? get available;

}
/// @nodoc
class _$DeviceFirmwareCopyWithImpl<$Res>
    implements $DeviceFirmwareCopyWith<$Res> {
  _$DeviceFirmwareCopyWithImpl(this._self, this._then);

  final DeviceFirmware _self;
  final $Res Function(DeviceFirmware) _then;

/// Create a copy of DeviceFirmware
/// with the given fields replaced by the non-null parameter values.
@pragma('vm:prefer-inline') @override $Res call({Object? currentVersion = freezed,Object? available = freezed,Object? upgradeStatus = freezed,Object? upgradeReason = freezed,Object? additionalProperties = null,}) {
  return _then(DeviceFirmware(
currentVersion: freezed == currentVersion ? _self.currentVersion : currentVersion // ignore: cast_nullable_to_non_nullable
as String?,available: freezed == available ? _self.available : available // ignore: cast_nullable_to_non_nullable
as FirmwareRelease?,upgradeStatus: freezed == upgradeStatus ? _self.upgradeStatus : upgradeStatus // ignore: cast_nullable_to_non_nullable
as FirmwareUpgradeStatus?,upgradeReason: freezed == upgradeReason ? _self.upgradeReason : upgradeReason // ignore: cast_nullable_to_non_nullable
as String?,additionalProperties: null == additionalProperties ? _self.additionalProperties : additionalProperties // ignore: cast_nullable_to_non_nullable
as Map<String, Object?>,
  ));
}
/// Create a copy of DeviceFirmware
/// with the given fields replaced by the non-null parameter values.
@override
@pragma('vm:prefer-inline')
$FirmwareReleaseCopyWith<$Res>? get available {
    if (_self.available == null) {
    return null;
  }

  return $FirmwareReleaseCopyWith<$Res>(_self.available!, (value) {
    return _then(_self.copyWith(available: value));
  });
}
}


/// Adds pattern-matching-related methods to [DeviceFirmware].
extension DeviceFirmwarePatterns on DeviceFirmware {
/// A variant of `map` that fallback to returning `orElse`.
///
/// It is equivalent to doing:
/// ```dart
/// switch (sealedClass) {
///   case final Subclass value:
///     return ...;
///   case _:
///     return orElse();
/// }
/// ```

@optionalTypeArgs TResult maybeMap<TResult extends Object?>({required TResult orElse(),}){
final _that = this;
switch (_that) {
case _:
  return orElse();

}
}
/// A `switch`-like method, using callbacks.
///
/// Callbacks receives the raw object, upcasted.
/// It is equivalent to doing:
/// ```dart
/// switch (sealedClass) {
///   case final Subclass value:
///     return ...;
///   case final Subclass2 value:
///     return ...;
/// }
/// ```

@optionalTypeArgs TResult map<TResult extends Object?>(){
final _that = this;
switch (_that) {
case _:
  throw StateError('Unexpected subclass');

}
}
/// A variant of `map` that fallback to returning `null`.
///
/// It is equivalent to doing:
/// ```dart
/// switch (sealedClass) {
///   case final Subclass value:
///     return ...;
///   case _:
///     return null;
/// }
/// ```

@optionalTypeArgs TResult? mapOrNull<TResult extends Object?>(){
final _that = this;
switch (_that) {
case _:
  return null;

}
}
/// A variant of `when` that fallback to an `orElse` callback.
///
/// It is equivalent to doing:
/// ```dart
/// switch (sealedClass) {
///   case Subclass(:final field):
///     return ...;
///   case _:
///     return orElse();
/// }
/// ```

@optionalTypeArgs TResult maybeWhen<TResult extends Object?>({required TResult orElse(),}) {final _that = this;
switch (_that) {
case _:
  return orElse();

}
}
/// A `switch`-like method, using callbacks.
///
/// As opposed to `map`, this offers destructuring.
/// It is equivalent to doing:
/// ```dart
/// switch (sealedClass) {
///   case Subclass(:final field):
///     return ...;
///   case Subclass2(:final field2):
///     return ...;
/// }
/// ```

@optionalTypeArgs TResult when<TResult extends Object?>() {final _that = this;
switch (_that) {
case _:
  throw StateError('Unexpected subclass');

}
}
/// A variant of `when` that fallback to returning `null`
///
/// It is equivalent to doing:
/// ```dart
/// switch (sealedClass) {
///   case Subclass(:final field):
///     return ...;
///   case _:
///     return null;
/// }
/// ```

@optionalTypeArgs TResult? whenOrNull<TResult extends Object?>() {final _that = this;
switch (_that) {
case _:
  return null;

}
}

}

// dart format on
