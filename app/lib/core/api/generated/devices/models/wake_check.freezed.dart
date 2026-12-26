// GENERATED CODE - DO NOT MODIFY BY HAND
// coverage:ignore-file
// ignore_for_file: type=lint, type=warning, deprecated_member_use, deprecated_member_use_from_same_package
// ignore_for_file: unused_element, deprecated_member_use, deprecated_member_use_from_same_package, use_function_type_syntax_for_parameters, unnecessary_const, avoid_init_to_null, invalid_override_different_default_values_named, prefer_expression_function_bodies, annotate_overrides, invalid_annotation_target, unnecessary_question_mark

part of 'wake_check.dart';

// **************************************************************************
// FreezedGenerator
// **************************************************************************

// GENERATED CODE - DO NOT MODIFY BY HAND
// dart format off
T _$identity<T>(T value) => value;
/// @nodoc
mixin _$WakeCheck {


/// Create a copy of WakeCheck
/// with the given fields replaced by the non-null parameter values.
@JsonKey(includeFromJson: false, includeToJson: false)
@pragma('vm:prefer-inline')
$WakeCheckCopyWith<WakeCheck> get copyWith => _$WakeCheckCopyWithImpl<WakeCheck>(this as WakeCheck, _$identity);



@override
bool operator ==(Object other) {
  final _this = this as WakeCheck;
  return identical(this, other) || (other.runtimeType == runtimeType&&other is WakeCheck&&(identical(other.state, _this.state) || other.state == _this.state)&&(identical(other.lapsedReason, _this.lapsedReason) || other.lapsedReason == _this.lapsedReason)&&(identical(other.providerId, _this.providerId) || other.providerId == _this.providerId)&&(identical(other.available, _this.available) || other.available == _this.available)&&(identical(other.version, _this.version) || other.version == _this.version)&&(identical(other.granted, _this.granted) || other.granted == _this.granted)&&(identical(other.grantedAt, _this.grantedAt) || other.grantedAt == _this.grantedAt)&&(identical(other.purpose, _this.purpose) || other.purpose == _this.purpose)&&(identical(other.sentTo, _this.sentTo) || other.sentTo == _this.sentTo)&&(identical(other.providerName, _this.providerName) || other.providerName == _this.providerName)&&(identical(other.keptByPlatform, _this.keptByPlatform) || other.keptByPlatform == _this.keptByPlatform)&&const DeepCollectionEquality().equals(other.additionalProperties, _this.additionalProperties));
}


@override
int get hashCode {
  final _this = this as WakeCheck;
  return Object.hash(runtimeType,_this.state,_this.lapsedReason,_this.providerId,_this.available,_this.version,_this.granted,_this.grantedAt,_this.purpose,_this.sentTo,_this.providerName,_this.keptByPlatform,const DeepCollectionEquality().hash(_this.additionalProperties));
}

@override
String toString() {
  final _this = this as WakeCheck;
  return 'WakeCheck(state: ${_this.state}, lapsedReason: ${_this.lapsedReason}, providerId: ${_this.providerId}, available: ${_this.available}, version: ${_this.version}, granted: ${_this.granted}, grantedAt: ${_this.grantedAt}, purpose: ${_this.purpose}, sentTo: ${_this.sentTo}, providerName: ${_this.providerName}, keptByPlatform: ${_this.keptByPlatform}, additionalProperties: ${_this.additionalProperties})';
}


}

/// @nodoc
abstract mixin class $WakeCheckCopyWith<$Res>  {
  factory $WakeCheckCopyWith(WakeCheck value, $Res Function(WakeCheck) _then) = _$WakeCheckCopyWithImpl;
@useResult
$Res call({
@JsonKey(required: true, disallowNullValue: true, fromJson: WakeCheck._read_state, toJson: WakeCheck._write_state) WakeCheckState state,@JsonKey(name: "lapsed_reason", required: true, fromJson: WakeCheck._read_lapsedReason, toJson: WakeCheck._write_lapsedReason) WakeCheckLapsedReason? lapsedReason,@JsonKey(name: "provider_id", required: true) String? providerId,@JsonKey(required: true, disallowNullValue: true) bool available,@JsonKey(required: true) String? version,@JsonKey(required: true, disallowNullValue: true) bool granted,@JsonKey(name: "granted_at", required: true, fromJson: WakeCheck._read_grantedAt, toJson: WakeCheck._write_grantedAt) DateTime? grantedAt,@JsonKey(required: true, disallowNullValue: true, fromJson: WakeCheck._read_purpose, toJson: WakeCheck._write_purpose) WakeCheckPurpose purpose,@JsonKey(name: "sent_to", required: true, disallowNullValue: true, fromJson: WakeCheck._read_sentTo, toJson: WakeCheck._write_sentTo) WakeCheckSentTo sentTo,@JsonKey(name: "provider_name", required: true) String? providerName,@JsonKey(name: "kept_by_platform", required: true, disallowNullValue: true) bool keptByPlatform,@JsonKey(readValue: WakeCheck._extras, fromJson: WakeCheck._readExtras, includeToJson: false) Map<String, Object?> additionalProperties
});




}
/// @nodoc
class _$WakeCheckCopyWithImpl<$Res>
    implements $WakeCheckCopyWith<$Res> {
  _$WakeCheckCopyWithImpl(this._self, this._then);

  final WakeCheck _self;
  final $Res Function(WakeCheck) _then;

/// Create a copy of WakeCheck
/// with the given fields replaced by the non-null parameter values.
@pragma('vm:prefer-inline') @override $Res call({Object? state = null,Object? lapsedReason = freezed,Object? providerId = freezed,Object? available = null,Object? version = freezed,Object? granted = null,Object? grantedAt = freezed,Object? purpose = null,Object? sentTo = null,Object? providerName = freezed,Object? keptByPlatform = null,Object? additionalProperties = null,}) {
  return _then(WakeCheck(
state: null == state ? _self.state : state // ignore: cast_nullable_to_non_nullable
as WakeCheckState,lapsedReason: freezed == lapsedReason ? _self.lapsedReason : lapsedReason // ignore: cast_nullable_to_non_nullable
as WakeCheckLapsedReason?,providerId: freezed == providerId ? _self.providerId : providerId // ignore: cast_nullable_to_non_nullable
as String?,available: null == available ? _self.available : available // ignore: cast_nullable_to_non_nullable
as bool,version: freezed == version ? _self.version : version // ignore: cast_nullable_to_non_nullable
as String?,granted: null == granted ? _self.granted : granted // ignore: cast_nullable_to_non_nullable
as bool,grantedAt: freezed == grantedAt ? _self.grantedAt : grantedAt // ignore: cast_nullable_to_non_nullable
as DateTime?,purpose: null == purpose ? _self.purpose : purpose // ignore: cast_nullable_to_non_nullable
as WakeCheckPurpose,sentTo: null == sentTo ? _self.sentTo : sentTo // ignore: cast_nullable_to_non_nullable
as WakeCheckSentTo,providerName: freezed == providerName ? _self.providerName : providerName // ignore: cast_nullable_to_non_nullable
as String?,keptByPlatform: null == keptByPlatform ? _self.keptByPlatform : keptByPlatform // ignore: cast_nullable_to_non_nullable
as bool,additionalProperties: null == additionalProperties ? _self.additionalProperties : additionalProperties // ignore: cast_nullable_to_non_nullable
as Map<String, Object?>,
  ));
}

}


/// Adds pattern-matching-related methods to [WakeCheck].
extension WakeCheckPatterns on WakeCheck {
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
