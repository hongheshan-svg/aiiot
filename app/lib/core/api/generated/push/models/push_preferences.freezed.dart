// GENERATED CODE - DO NOT MODIFY BY HAND
// coverage:ignore-file
// ignore_for_file: type=lint, type=warning, deprecated_member_use, deprecated_member_use_from_same_package
// ignore_for_file: unused_element, deprecated_member_use, deprecated_member_use_from_same_package, use_function_type_syntax_for_parameters, unnecessary_const, avoid_init_to_null, invalid_override_different_default_values_named, prefer_expression_function_bodies, annotate_overrides, invalid_annotation_target, unnecessary_question_mark

part of 'push_preferences.dart';

// **************************************************************************
// FreezedGenerator
// **************************************************************************

// GENERATED CODE - DO NOT MODIFY BY HAND
// dart format off
T _$identity<T>(T value) => value;
/// @nodoc
mixin _$PushPreferences {


/// Create a copy of PushPreferences
/// with the given fields replaced by the non-null parameter values.
@JsonKey(includeFromJson: false, includeToJson: false)
@pragma('vm:prefer-inline')
$PushPreferencesCopyWith<PushPreferences> get copyWith => _$PushPreferencesCopyWithImpl<PushPreferences>(this as PushPreferences, _$identity);



@override
bool operator ==(Object other) {
  final _this = this as PushPreferences;
  return identical(this, other) || (other.runtimeType == runtimeType&&other is PushPreferences&&(identical(other.enabled, _this.enabled) || other.enabled == _this.enabled)&&(identical(other.minSeverity, _this.minSeverity) || other.minSeverity == _this.minSeverity)&&(identical(other.quietHours, _this.quietHours) || other.quietHours == _this.quietHours)&&(identical(other.timezone, _this.timezone) || other.timezone == _this.timezone)&&const DeepCollectionEquality().equals(other.mutedDeviceIds, _this.mutedDeviceIds));
}


@override
int get hashCode {
  final _this = this as PushPreferences;
  return Object.hash(runtimeType,_this.enabled,_this.minSeverity,_this.quietHours,_this.timezone,const DeepCollectionEquality().hash(_this.mutedDeviceIds));
}

@override
String toString() {
  final _this = this as PushPreferences;
  return 'PushPreferences(enabled: ${_this.enabled}, minSeverity: ${_this.minSeverity}, quietHours: ${_this.quietHours}, timezone: ${_this.timezone}, mutedDeviceIds: ${_this.mutedDeviceIds})';
}


}

/// @nodoc
abstract mixin class $PushPreferencesCopyWith<$Res>  {
  factory $PushPreferencesCopyWith(PushPreferences value, $Res Function(PushPreferences) _then) = _$PushPreferencesCopyWithImpl;
@useResult
$Res call({
@JsonKey(required: true, disallowNullValue: true) bool enabled,@JsonKey(name: "min_severity", required: true, disallowNullValue: true, fromJson: PushPreferences._read_minSeverity, toJson: PushPreferences._write_minSeverity) PushPreferencesMinSeverity minSeverity,@JsonKey(name: "quiet_hours", required: true, disallowNullValue: true) QuietHours quietHours,@JsonKey(required: true) String? timezone,@JsonKey(name: "muted_device_ids", required: true, disallowNullValue: true, fromJson: PushPreferences._read_mutedDeviceIds, toJson: PushPreferences._write_mutedDeviceIds) List<String> mutedDeviceIds
});


$QuietHoursCopyWith<$Res> get quietHours;

}
/// @nodoc
class _$PushPreferencesCopyWithImpl<$Res>
    implements $PushPreferencesCopyWith<$Res> {
  _$PushPreferencesCopyWithImpl(this._self, this._then);

  final PushPreferences _self;
  final $Res Function(PushPreferences) _then;

/// Create a copy of PushPreferences
/// with the given fields replaced by the non-null parameter values.
@pragma('vm:prefer-inline') @override $Res call({Object? enabled = null,Object? minSeverity = null,Object? quietHours = null,Object? timezone = freezed,Object? mutedDeviceIds = null,}) {
  return _then(PushPreferences(
enabled: null == enabled ? _self.enabled : enabled // ignore: cast_nullable_to_non_nullable
as bool,minSeverity: null == minSeverity ? _self.minSeverity : minSeverity // ignore: cast_nullable_to_non_nullable
as PushPreferencesMinSeverity,quietHours: null == quietHours ? _self.quietHours : quietHours // ignore: cast_nullable_to_non_nullable
as QuietHours,timezone: freezed == timezone ? _self.timezone : timezone // ignore: cast_nullable_to_non_nullable
as String?,mutedDeviceIds: null == mutedDeviceIds ? _self.mutedDeviceIds : mutedDeviceIds // ignore: cast_nullable_to_non_nullable
as List<String>,
  ));
}
/// Create a copy of PushPreferences
/// with the given fields replaced by the non-null parameter values.
@override
@pragma('vm:prefer-inline')
$QuietHoursCopyWith<$Res> get quietHours {
  
  return $QuietHoursCopyWith<$Res>(_self.quietHours, (value) {
    return _then(_self.copyWith(quietHours: value));
  });
}
}


/// Adds pattern-matching-related methods to [PushPreferences].
extension PushPreferencesPatterns on PushPreferences {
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
