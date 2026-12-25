// GENERATED CODE - DO NOT MODIFY BY HAND
// coverage:ignore-file
// ignore_for_file: type=lint, type=warning, deprecated_member_use, deprecated_member_use_from_same_package
// ignore_for_file: unused_element, deprecated_member_use, deprecated_member_use_from_same_package, use_function_type_syntax_for_parameters, unnecessary_const, avoid_init_to_null, invalid_override_different_default_values_named, prefer_expression_function_bodies, annotate_overrides, invalid_annotation_target, unnecessary_question_mark

part of 'device_update.dart';

// **************************************************************************
// FreezedGenerator
// **************************************************************************

// GENERATED CODE - DO NOT MODIFY BY HAND
// dart format off
T _$identity<T>(T value) => value;
/// @nodoc
mixin _$DeviceUpdate {


/// Create a copy of DeviceUpdate
/// with the given fields replaced by the non-null parameter values.
@JsonKey(includeFromJson: false, includeToJson: false)
@pragma('vm:prefer-inline')
$DeviceUpdateCopyWith<DeviceUpdate> get copyWith => _$DeviceUpdateCopyWithImpl<DeviceUpdate>(this as DeviceUpdate, _$identity);



@override
bool operator ==(Object other) {
  final _this = this as DeviceUpdate;
  return identical(this, other) || (other.runtimeType == runtimeType&&other is DeviceUpdate&&(identical(other.name, _this.name) || other.name == _this.name)&&(identical(other.agentId, _this.agentId) || other.agentId == _this.agentId)&&(identical(other.voiceLock, _this.voiceLock) || other.voiceLock == _this.voiceLock)&&const DeepCollectionEquality().equals(other.additionalProperties, _this.additionalProperties));
}


@override
int get hashCode {
  final _this = this as DeviceUpdate;
  return Object.hash(runtimeType,_this.name,_this.agentId,_this.voiceLock,const DeepCollectionEquality().hash(_this.additionalProperties));
}

@override
String toString() {
  final _this = this as DeviceUpdate;
  return 'DeviceUpdate(name: ${_this.name}, agentId: ${_this.agentId}, voiceLock: ${_this.voiceLock}, additionalProperties: ${_this.additionalProperties})';
}


}

/// @nodoc
abstract mixin class $DeviceUpdateCopyWith<$Res>  {
  factory $DeviceUpdateCopyWith(DeviceUpdate value, $Res Function(DeviceUpdate) _then) = _$DeviceUpdateCopyWithImpl;
@useResult
$Res call({
@JsonKey(includeIfNull: false, fromJson: DeviceUpdate._read_name, toJson: DeviceUpdate._write_name) String? name,@JsonKey(name: "agent_id", includeIfNull: false, fromJson: DeviceUpdate._read_agentId, toJson: DeviceUpdate._write_agentId) String? agentId,@JsonKey(name: "voice_lock", includeIfNull: false, fromJson: DeviceUpdate._read_voiceLock, toJson: DeviceUpdate._write_voiceLock) VoiceLock? voiceLock,@JsonKey(readValue: DeviceUpdate._extras, fromJson: DeviceUpdate._readExtras, includeToJson: false) Map<String, Object?> additionalProperties
});




}
/// @nodoc
class _$DeviceUpdateCopyWithImpl<$Res>
    implements $DeviceUpdateCopyWith<$Res> {
  _$DeviceUpdateCopyWithImpl(this._self, this._then);

  final DeviceUpdate _self;
  final $Res Function(DeviceUpdate) _then;

/// Create a copy of DeviceUpdate
/// with the given fields replaced by the non-null parameter values.
@pragma('vm:prefer-inline') @override $Res call({Object? name = freezed,Object? agentId = freezed,Object? voiceLock = freezed,Object? additionalProperties = null,}) {
  return _then(DeviceUpdate(
name: freezed == name ? _self.name : name // ignore: cast_nullable_to_non_nullable
as String?,agentId: freezed == agentId ? _self.agentId : agentId // ignore: cast_nullable_to_non_nullable
as String?,voiceLock: freezed == voiceLock ? _self.voiceLock : voiceLock // ignore: cast_nullable_to_non_nullable
as VoiceLock?,additionalProperties: null == additionalProperties ? _self.additionalProperties : additionalProperties // ignore: cast_nullable_to_non_nullable
as Map<String, Object?>,
  ));
}

}


/// Adds pattern-matching-related methods to [DeviceUpdate].
extension DeviceUpdatePatterns on DeviceUpdate {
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
