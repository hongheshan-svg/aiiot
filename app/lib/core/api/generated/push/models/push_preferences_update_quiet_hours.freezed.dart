// GENERATED CODE - DO NOT MODIFY BY HAND
// coverage:ignore-file
// ignore_for_file: type=lint, type=warning, deprecated_member_use, deprecated_member_use_from_same_package
// ignore_for_file: unused_element, deprecated_member_use, deprecated_member_use_from_same_package, use_function_type_syntax_for_parameters, unnecessary_const, avoid_init_to_null, invalid_override_different_default_values_named, prefer_expression_function_bodies, annotate_overrides, invalid_annotation_target, unnecessary_question_mark

part of 'push_preferences_update_quiet_hours.dart';

// **************************************************************************
// FreezedGenerator
// **************************************************************************

// GENERATED CODE - DO NOT MODIFY BY HAND
// dart format off
T _$identity<T>(T value) => value;
/// @nodoc
mixin _$PushPreferencesUpdateQuietHours {


/// Create a copy of PushPreferencesUpdateQuietHours
/// with the given fields replaced by the non-null parameter values.
@JsonKey(includeFromJson: false, includeToJson: false)
@pragma('vm:prefer-inline')
$PushPreferencesUpdateQuietHoursCopyWith<PushPreferencesUpdateQuietHours> get copyWith => _$PushPreferencesUpdateQuietHoursCopyWithImpl<PushPreferencesUpdateQuietHours>(this as PushPreferencesUpdateQuietHours, _$identity);



@override
bool operator ==(Object other) {
  final _this = this as PushPreferencesUpdateQuietHours;
  return identical(this, other) || (other.runtimeType == runtimeType&&other is PushPreferencesUpdateQuietHours&&(identical(other.enabled, _this.enabled) || other.enabled == _this.enabled)&&(identical(other.start, _this.start) || other.start == _this.start)&&(identical(other.end, _this.end) || other.end == _this.end));
}


@override
int get hashCode {
  final _this = this as PushPreferencesUpdateQuietHours;
  return Object.hash(runtimeType,_this.enabled,_this.start,_this.end);
}

@override
String toString() {
  final _this = this as PushPreferencesUpdateQuietHours;
  return 'PushPreferencesUpdateQuietHours(enabled: ${_this.enabled}, start: ${_this.start}, end: ${_this.end})';
}


}

/// @nodoc
abstract mixin class $PushPreferencesUpdateQuietHoursCopyWith<$Res>  {
  factory $PushPreferencesUpdateQuietHoursCopyWith(PushPreferencesUpdateQuietHours value, $Res Function(PushPreferencesUpdateQuietHours) _then) = _$PushPreferencesUpdateQuietHoursCopyWithImpl;
@useResult
$Res call({
@JsonKey(includeIfNull: false) bool? enabled,@JsonKey(includeIfNull: false) String? start,@JsonKey(includeIfNull: false) String? end
});




}
/// @nodoc
class _$PushPreferencesUpdateQuietHoursCopyWithImpl<$Res>
    implements $PushPreferencesUpdateQuietHoursCopyWith<$Res> {
  _$PushPreferencesUpdateQuietHoursCopyWithImpl(this._self, this._then);

  final PushPreferencesUpdateQuietHours _self;
  final $Res Function(PushPreferencesUpdateQuietHours) _then;

/// Create a copy of PushPreferencesUpdateQuietHours
/// with the given fields replaced by the non-null parameter values.
@pragma('vm:prefer-inline') @override $Res call({Object? enabled = freezed,Object? start = freezed,Object? end = freezed,}) {
  return _then(PushPreferencesUpdateQuietHours(
enabled: freezed == enabled ? _self.enabled : enabled // ignore: cast_nullable_to_non_nullable
as bool?,start: freezed == start ? _self.start : start // ignore: cast_nullable_to_non_nullable
as String?,end: freezed == end ? _self.end : end // ignore: cast_nullable_to_non_nullable
as String?,
  ));
}

}


/// Adds pattern-matching-related methods to [PushPreferencesUpdateQuietHours].
extension PushPreferencesUpdateQuietHoursPatterns on PushPreferencesUpdateQuietHours {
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
