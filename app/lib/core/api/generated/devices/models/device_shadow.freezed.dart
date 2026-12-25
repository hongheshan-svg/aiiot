// GENERATED CODE - DO NOT MODIFY BY HAND
// coverage:ignore-file
// ignore_for_file: type=lint, type=warning, deprecated_member_use, deprecated_member_use_from_same_package
// ignore_for_file: unused_element, deprecated_member_use, deprecated_member_use_from_same_package, use_function_type_syntax_for_parameters, unnecessary_const, avoid_init_to_null, invalid_override_different_default_values_named, prefer_expression_function_bodies, annotate_overrides, invalid_annotation_target, unnecessary_question_mark

part of 'device_shadow.dart';

// **************************************************************************
// FreezedGenerator
// **************************************************************************

// GENERATED CODE - DO NOT MODIFY BY HAND
// dart format off
T _$identity<T>(T value) => value;
/// @nodoc
mixin _$DeviceShadow {


/// Create a copy of DeviceShadow
/// with the given fields replaced by the non-null parameter values.
@JsonKey(includeFromJson: false, includeToJson: false)
@pragma('vm:prefer-inline')
$DeviceShadowCopyWith<DeviceShadow> get copyWith => _$DeviceShadowCopyWithImpl<DeviceShadow>(this as DeviceShadow, _$identity);



@override
bool operator ==(Object other) {
  final _this = this as DeviceShadow;
  return identical(this, other) || (other.runtimeType == runtimeType&&other is DeviceShadow&&const DeepCollectionEquality().equals(other.reported, _this.reported)&&const DeepCollectionEquality().equals(other.desired, _this.desired)&&const DeepCollectionEquality().equals(other.failed, _this.failed)&&(identical(other.version, _this.version) || other.version == _this.version)&&(identical(other.updatedAt, _this.updatedAt) || other.updatedAt == _this.updatedAt)&&const DeepCollectionEquality().equals(other.additionalProperties, _this.additionalProperties));
}


@override
int get hashCode {
  final _this = this as DeviceShadow;
  return Object.hash(runtimeType,const DeepCollectionEquality().hash(_this.reported),const DeepCollectionEquality().hash(_this.desired),const DeepCollectionEquality().hash(_this.failed),_this.version,_this.updatedAt,const DeepCollectionEquality().hash(_this.additionalProperties));
}

@override
String toString() {
  final _this = this as DeviceShadow;
  return 'DeviceShadow(reported: ${_this.reported}, desired: ${_this.desired}, failed: ${_this.failed}, version: ${_this.version}, updatedAt: ${_this.updatedAt}, additionalProperties: ${_this.additionalProperties})';
}


}

/// @nodoc
abstract mixin class $DeviceShadowCopyWith<$Res>  {
  factory $DeviceShadowCopyWith(DeviceShadow value, $Res Function(DeviceShadow) _then) = _$DeviceShadowCopyWithImpl;
@useResult
$Res call({
@JsonKey(required: true, disallowNullValue: true) Map<String, Object?> reported,@JsonKey(required: true, disallowNullValue: true) Map<String, Object?> desired,@JsonKey(includeIfNull: false) Map<String, PropertyFailure>? failed,@JsonKey(required: true, disallowNullValue: true, fromJson: DeviceShadow._read_version, toJson: DeviceShadow._write_version) int version,@JsonKey(name: "updated_at", required: true, disallowNullValue: true, fromJson: DeviceShadow._read_updatedAt, toJson: DeviceShadow._write_updatedAt) DateTime updatedAt,@JsonKey(readValue: DeviceShadow._extras, fromJson: DeviceShadow._readExtras, includeToJson: false) Map<String, Object?> additionalProperties
});




}
/// @nodoc
class _$DeviceShadowCopyWithImpl<$Res>
    implements $DeviceShadowCopyWith<$Res> {
  _$DeviceShadowCopyWithImpl(this._self, this._then);

  final DeviceShadow _self;
  final $Res Function(DeviceShadow) _then;

/// Create a copy of DeviceShadow
/// with the given fields replaced by the non-null parameter values.
@pragma('vm:prefer-inline') @override $Res call({Object? reported = null,Object? desired = null,Object? failed = freezed,Object? version = null,Object? updatedAt = null,Object? additionalProperties = null,}) {
  return _then(DeviceShadow(
reported: null == reported ? _self.reported : reported // ignore: cast_nullable_to_non_nullable
as Map<String, Object?>,desired: null == desired ? _self.desired : desired // ignore: cast_nullable_to_non_nullable
as Map<String, Object?>,failed: freezed == failed ? _self.failed : failed // ignore: cast_nullable_to_non_nullable
as Map<String, PropertyFailure>?,version: null == version ? _self.version : version // ignore: cast_nullable_to_non_nullable
as int,updatedAt: null == updatedAt ? _self.updatedAt : updatedAt // ignore: cast_nullable_to_non_nullable
as DateTime,additionalProperties: null == additionalProperties ? _self.additionalProperties : additionalProperties // ignore: cast_nullable_to_non_nullable
as Map<String, Object?>,
  ));
}

}


/// Adds pattern-matching-related methods to [DeviceShadow].
extension DeviceShadowPatterns on DeviceShadow {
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
