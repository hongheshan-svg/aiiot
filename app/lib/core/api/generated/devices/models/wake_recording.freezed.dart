// GENERATED CODE - DO NOT MODIFY BY HAND
// coverage:ignore-file
// ignore_for_file: type=lint, type=warning, deprecated_member_use, deprecated_member_use_from_same_package
// ignore_for_file: unused_element, deprecated_member_use, deprecated_member_use_from_same_package, use_function_type_syntax_for_parameters, unnecessary_const, avoid_init_to_null, invalid_override_different_default_values_named, prefer_expression_function_bodies, annotate_overrides, invalid_annotation_target, unnecessary_question_mark

part of 'wake_recording.dart';

// **************************************************************************
// FreezedGenerator
// **************************************************************************

// GENERATED CODE - DO NOT MODIFY BY HAND
// dart format off
T _$identity<T>(T value) => value;
/// @nodoc
mixin _$WakeRecording {


/// Create a copy of WakeRecording
/// with the given fields replaced by the non-null parameter values.
@JsonKey(includeFromJson: false, includeToJson: false)
@pragma('vm:prefer-inline')
$WakeRecordingCopyWith<WakeRecording> get copyWith => _$WakeRecordingCopyWithImpl<WakeRecording>(this as WakeRecording, _$identity);



@override
bool operator ==(Object other) {
  final _this = this as WakeRecording;
  return identical(this, other) || (other.runtimeType == runtimeType&&other is WakeRecording&&(identical(other.state, _this.state) || other.state == _this.state)&&(identical(other.lapsedReason, _this.lapsedReason) || other.lapsedReason == _this.lapsedReason)&&(identical(other.retentionDays, _this.retentionDays) || other.retentionDays == _this.retentionDays)&&(identical(other.earlierCount, _this.earlierCount) || other.earlierCount == _this.earlierCount)&&(identical(other.earlierCovered, _this.earlierCovered) || other.earlierCovered == _this.earlierCovered)&&(identical(other.available, _this.available) || other.available == _this.available)&&(identical(other.version, _this.version) || other.version == _this.version)&&(identical(other.granted, _this.granted) || other.granted == _this.granted)&&(identical(other.grantedAt, _this.grantedAt) || other.grantedAt == _this.grantedAt)&&(identical(other.count, _this.count) || other.count == _this.count)&&const DeepCollectionEquality().equals(other.additionalProperties, _this.additionalProperties));
}


@override
int get hashCode {
  final _this = this as WakeRecording;
  return Object.hash(runtimeType,_this.state,_this.lapsedReason,_this.retentionDays,_this.earlierCount,_this.earlierCovered,_this.available,_this.version,_this.granted,_this.grantedAt,_this.count,const DeepCollectionEquality().hash(_this.additionalProperties));
}

@override
String toString() {
  final _this = this as WakeRecording;
  return 'WakeRecording(state: ${_this.state}, lapsedReason: ${_this.lapsedReason}, retentionDays: ${_this.retentionDays}, earlierCount: ${_this.earlierCount}, earlierCovered: ${_this.earlierCovered}, available: ${_this.available}, version: ${_this.version}, granted: ${_this.granted}, grantedAt: ${_this.grantedAt}, count: ${_this.count}, additionalProperties: ${_this.additionalProperties})';
}


}

/// @nodoc
abstract mixin class $WakeRecordingCopyWith<$Res>  {
  factory $WakeRecordingCopyWith(WakeRecording value, $Res Function(WakeRecording) _then) = _$WakeRecordingCopyWithImpl;
@useResult
$Res call({
@JsonKey(required: true, disallowNullValue: true, fromJson: WakeRecording._read_state, toJson: WakeRecording._write_state) WakeRecordingState state,@JsonKey(name: "lapsed_reason", required: true, fromJson: WakeRecording._read_lapsedReason, toJson: WakeRecording._write_lapsedReason) WakeRecordingLapsedReason? lapsedReason,@JsonKey(name: "retention_days", required: true, disallowNullValue: true, fromJson: WakeRecording._read_retentionDays, toJson: WakeRecording._write_retentionDays) int retentionDays,@JsonKey(name: "earlier_count", required: true, disallowNullValue: true, fromJson: WakeRecording._read_earlierCount, toJson: WakeRecording._write_earlierCount) int earlierCount,@JsonKey(name: "earlier_covered", required: true, disallowNullValue: true) bool earlierCovered,@JsonKey(required: true, disallowNullValue: true) bool available,@JsonKey(required: true) String? version,@JsonKey(required: true, disallowNullValue: true) bool granted,@JsonKey(name: "granted_at", required: true, fromJson: WakeRecording._read_grantedAt, toJson: WakeRecording._write_grantedAt) DateTime? grantedAt,@JsonKey(required: true, disallowNullValue: true, fromJson: WakeRecording._read_count, toJson: WakeRecording._write_count) int count,@JsonKey(readValue: WakeRecording._extras, fromJson: WakeRecording._readExtras, includeToJson: false) Map<String, Object?> additionalProperties
});




}
/// @nodoc
class _$WakeRecordingCopyWithImpl<$Res>
    implements $WakeRecordingCopyWith<$Res> {
  _$WakeRecordingCopyWithImpl(this._self, this._then);

  final WakeRecording _self;
  final $Res Function(WakeRecording) _then;

/// Create a copy of WakeRecording
/// with the given fields replaced by the non-null parameter values.
@pragma('vm:prefer-inline') @override $Res call({Object? state = null,Object? lapsedReason = freezed,Object? retentionDays = null,Object? earlierCount = null,Object? earlierCovered = null,Object? available = null,Object? version = freezed,Object? granted = null,Object? grantedAt = freezed,Object? count = null,Object? additionalProperties = null,}) {
  return _then(WakeRecording(
state: null == state ? _self.state : state // ignore: cast_nullable_to_non_nullable
as WakeRecordingState,lapsedReason: freezed == lapsedReason ? _self.lapsedReason : lapsedReason // ignore: cast_nullable_to_non_nullable
as WakeRecordingLapsedReason?,retentionDays: null == retentionDays ? _self.retentionDays : retentionDays // ignore: cast_nullable_to_non_nullable
as int,earlierCount: null == earlierCount ? _self.earlierCount : earlierCount // ignore: cast_nullable_to_non_nullable
as int,earlierCovered: null == earlierCovered ? _self.earlierCovered : earlierCovered // ignore: cast_nullable_to_non_nullable
as bool,available: null == available ? _self.available : available // ignore: cast_nullable_to_non_nullable
as bool,version: freezed == version ? _self.version : version // ignore: cast_nullable_to_non_nullable
as String?,granted: null == granted ? _self.granted : granted // ignore: cast_nullable_to_non_nullable
as bool,grantedAt: freezed == grantedAt ? _self.grantedAt : grantedAt // ignore: cast_nullable_to_non_nullable
as DateTime?,count: null == count ? _self.count : count // ignore: cast_nullable_to_non_nullable
as int,additionalProperties: null == additionalProperties ? _self.additionalProperties : additionalProperties // ignore: cast_nullable_to_non_nullable
as Map<String, Object?>,
  ));
}

}


/// Adds pattern-matching-related methods to [WakeRecording].
extension WakeRecordingPatterns on WakeRecording {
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
