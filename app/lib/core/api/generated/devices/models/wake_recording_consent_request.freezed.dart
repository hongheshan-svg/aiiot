// GENERATED CODE - DO NOT MODIFY BY HAND
// coverage:ignore-file
// ignore_for_file: type=lint, type=warning, deprecated_member_use, deprecated_member_use_from_same_package
// ignore_for_file: unused_element, deprecated_member_use, deprecated_member_use_from_same_package, use_function_type_syntax_for_parameters, unnecessary_const, avoid_init_to_null, invalid_override_different_default_values_named, prefer_expression_function_bodies, annotate_overrides, invalid_annotation_target, unnecessary_question_mark

part of 'wake_recording_consent_request.dart';

// **************************************************************************
// FreezedGenerator
// **************************************************************************

// GENERATED CODE - DO NOT MODIFY BY HAND
// dart format off
T _$identity<T>(T value) => value;
/// @nodoc
mixin _$WakeRecordingConsentRequest {


/// Create a copy of WakeRecordingConsentRequest
/// with the given fields replaced by the non-null parameter values.
@JsonKey(includeFromJson: false, includeToJson: false)
@pragma('vm:prefer-inline')
$WakeRecordingConsentRequestCopyWith<WakeRecordingConsentRequest> get copyWith => _$WakeRecordingConsentRequestCopyWithImpl<WakeRecordingConsentRequest>(this as WakeRecordingConsentRequest, _$identity);



@override
bool operator ==(Object other) {
  final _this = this as WakeRecordingConsentRequest;
  return identical(this, other) || (other.runtimeType == runtimeType&&other is WakeRecordingConsentRequest&&(identical(other.version, _this.version) || other.version == _this.version)&&(identical(other.includeEarlier, _this.includeEarlier) || other.includeEarlier == _this.includeEarlier));
}


@override
int get hashCode {
  final _this = this as WakeRecordingConsentRequest;
  return Object.hash(runtimeType,_this.version,_this.includeEarlier);
}

@override
String toString() {
  final _this = this as WakeRecordingConsentRequest;
  return 'WakeRecordingConsentRequest(version: ${_this.version}, includeEarlier: ${_this.includeEarlier})';
}


}

/// @nodoc
abstract mixin class $WakeRecordingConsentRequestCopyWith<$Res>  {
  factory $WakeRecordingConsentRequestCopyWith(WakeRecordingConsentRequest value, $Res Function(WakeRecordingConsentRequest) _then) = _$WakeRecordingConsentRequestCopyWithImpl;
@useResult
$Res call({
@JsonKey(required: true, disallowNullValue: true) String version,@JsonKey(name: "include_earlier", readValue: WakeRecordingConsentRequest._presentValue, fromJson: WakeRecordingConsentRequest._read_includeEarlier, toJson: WakeRecordingConsentRequest._write_includeEarlier) bool includeEarlier
});




}
/// @nodoc
class _$WakeRecordingConsentRequestCopyWithImpl<$Res>
    implements $WakeRecordingConsentRequestCopyWith<$Res> {
  _$WakeRecordingConsentRequestCopyWithImpl(this._self, this._then);

  final WakeRecordingConsentRequest _self;
  final $Res Function(WakeRecordingConsentRequest) _then;

/// Create a copy of WakeRecordingConsentRequest
/// with the given fields replaced by the non-null parameter values.
@pragma('vm:prefer-inline') @override $Res call({Object? version = null,Object? includeEarlier = null,}) {
  return _then(WakeRecordingConsentRequest(
version: null == version ? _self.version : version // ignore: cast_nullable_to_non_nullable
as String,includeEarlier: null == includeEarlier ? _self.includeEarlier : includeEarlier // ignore: cast_nullable_to_non_nullable
as bool,
  ));
}

}


/// Adds pattern-matching-related methods to [WakeRecordingConsentRequest].
extension WakeRecordingConsentRequestPatterns on WakeRecordingConsentRequest {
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
