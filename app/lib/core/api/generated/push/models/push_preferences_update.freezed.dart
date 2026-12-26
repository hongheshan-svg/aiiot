// GENERATED CODE - DO NOT MODIFY BY HAND
// coverage:ignore-file
// ignore_for_file: type=lint, type=warning, deprecated_member_use, deprecated_member_use_from_same_package
// ignore_for_file: unused_element, deprecated_member_use, deprecated_member_use_from_same_package, use_function_type_syntax_for_parameters, unnecessary_const, avoid_init_to_null, invalid_override_different_default_values_named, prefer_expression_function_bodies, annotate_overrides, invalid_annotation_target, unnecessary_question_mark

part of 'push_preferences_update.dart';

// **************************************************************************
// FreezedGenerator
// **************************************************************************

// GENERATED CODE - DO NOT MODIFY BY HAND
// dart format off
T _$identity<T>(T value) => value;
/// @nodoc
mixin _$PushPreferencesUpdate {


/// Create a copy of PushPreferencesUpdate
/// with the given fields replaced by the non-null parameter values.
@JsonKey(includeFromJson: false, includeToJson: false)
@pragma('vm:prefer-inline')
$PushPreferencesUpdateCopyWith<PushPreferencesUpdate> get copyWith => _$PushPreferencesUpdateCopyWithImpl<PushPreferencesUpdate>(this as PushPreferencesUpdate, _$identity);



@override
bool operator ==(Object other) {
  final _this = this as PushPreferencesUpdate;
  return identical(this, other) || (other.runtimeType == runtimeType&&other is PushPreferencesUpdate&&(identical(other.enabled, _this.enabled) || other.enabled == _this.enabled)&&(identical(other.minSeverity, _this.minSeverity) || other.minSeverity == _this.minSeverity)&&(identical(other.quietHours, _this.quietHours) || other.quietHours == _this.quietHours)&&(identical(other.timezone, _this.timezone) || other.timezone == _this.timezone));
}


@override
int get hashCode {
  final _this = this as PushPreferencesUpdate;
  return Object.hash(runtimeType,_this.enabled,_this.minSeverity,_this.quietHours,_this.timezone);
}

@override
String toString() {
  final _this = this as PushPreferencesUpdate;
  return 'PushPreferencesUpdate(enabled: ${_this.enabled}, minSeverity: ${_this.minSeverity}, quietHours: ${_this.quietHours}, timezone: ${_this.timezone})';
}


}

/// @nodoc
abstract mixin class $PushPreferencesUpdateCopyWith<$Res>  {
  factory $PushPreferencesUpdateCopyWith(PushPreferencesUpdate value, $Res Function(PushPreferencesUpdate) _then) = _$PushPreferencesUpdateCopyWithImpl;
@useResult
$Res call({
@JsonKey(includeIfNull: false) bool? enabled,@JsonKey(name: "min_severity", includeIfNull: false, fromJson: PushPreferencesUpdate._read_minSeverity, toJson: PushPreferencesUpdate._write_minSeverity) PushPreferencesUpdateMinSeverity? minSeverity,@JsonKey(name: "quiet_hours", includeIfNull: false) PushPreferencesUpdateQuietHours? quietHours,@JsonKey(includeIfNull: false) String? timezone
});


$PushPreferencesUpdateQuietHoursCopyWith<$Res>? get quietHours;

}
/// @nodoc
class _$PushPreferencesUpdateCopyWithImpl<$Res>
    implements $PushPreferencesUpdateCopyWith<$Res> {
  _$PushPreferencesUpdateCopyWithImpl(this._self, this._then);

  final PushPreferencesUpdate _self;
  final $Res Function(PushPreferencesUpdate) _then;

/// Create a copy of PushPreferencesUpdate
/// with the given fields replaced by the non-null parameter values.
@pragma('vm:prefer-inline') @override $Res call({Object? enabled = freezed,Object? minSeverity = freezed,Object? quietHours = freezed,Object? timezone = freezed,}) {
  return _then(PushPreferencesUpdate(
enabled: freezed == enabled ? _self.enabled : enabled // ignore: cast_nullable_to_non_nullable
as bool?,minSeverity: freezed == minSeverity ? _self.minSeverity : minSeverity // ignore: cast_nullable_to_non_nullable
as PushPreferencesUpdateMinSeverity?,quietHours: freezed == quietHours ? _self.quietHours : quietHours // ignore: cast_nullable_to_non_nullable
as PushPreferencesUpdateQuietHours?,timezone: freezed == timezone ? _self.timezone : timezone // ignore: cast_nullable_to_non_nullable
as String?,
  ));
}
/// Create a copy of PushPreferencesUpdate
/// with the given fields replaced by the non-null parameter values.
@override
@pragma('vm:prefer-inline')
$PushPreferencesUpdateQuietHoursCopyWith<$Res>? get quietHours {
    if (_self.quietHours == null) {
    return null;
  }

  return $PushPreferencesUpdateQuietHoursCopyWith<$Res>(_self.quietHours!, (value) {
    return _then(_self.copyWith(quietHours: value));
  });
}
}


/// Adds pattern-matching-related methods to [PushPreferencesUpdate].
extension PushPreferencesUpdatePatterns on PushPreferencesUpdate {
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
