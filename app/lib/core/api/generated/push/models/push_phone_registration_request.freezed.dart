// GENERATED CODE - DO NOT MODIFY BY HAND
// coverage:ignore-file
// ignore_for_file: type=lint, type=warning, deprecated_member_use, deprecated_member_use_from_same_package
// ignore_for_file: unused_element, deprecated_member_use, deprecated_member_use_from_same_package, use_function_type_syntax_for_parameters, unnecessary_const, avoid_init_to_null, invalid_override_different_default_values_named, prefer_expression_function_bodies, annotate_overrides, invalid_annotation_target, unnecessary_question_mark

part of 'push_phone_registration_request.dart';

// **************************************************************************
// FreezedGenerator
// **************************************************************************

// GENERATED CODE - DO NOT MODIFY BY HAND
// dart format off
T _$identity<T>(T value) => value;
/// @nodoc
mixin _$PushPhoneRegistration$Request {


/// Create a copy of PushPhoneRegistration$Request
/// with the given fields replaced by the non-null parameter values.
@JsonKey(includeFromJson: false, includeToJson: false)
@pragma('vm:prefer-inline')
$PushPhoneRegistration$RequestCopyWith<PushPhoneRegistration$Request> get copyWith => _$PushPhoneRegistration$RequestCopyWithImpl<PushPhoneRegistration$Request>(this as PushPhoneRegistration$Request, _$identity);



@override
bool operator ==(Object other) {
  final _this = this as PushPhoneRegistration$Request;
  return identical(this, other) || (other.runtimeType == runtimeType&&other is PushPhoneRegistration$Request&&(identical(other.platform, _this.platform) || other.platform == _this.platform)&&(identical(other.channel, _this.channel) || other.channel == _this.channel)&&(identical(other.token, _this.token) || other.token == _this.token)&&(identical(other.locale, _this.locale) || other.locale == _this.locale)&&(identical(other.timezone, _this.timezone) || other.timezone == _this.timezone));
}


@override
int get hashCode {
  final _this = this as PushPhoneRegistration$Request;
  return Object.hash(runtimeType,_this.platform,_this.channel,_this.token,_this.locale,_this.timezone);
}

@override
String toString() {
  final _this = this as PushPhoneRegistration$Request;
  return 'PushPhoneRegistration\$Request(platform: ${_this.platform}, channel: ${_this.channel}, token: ${_this.token}, locale: ${_this.locale}, timezone: ${_this.timezone})';
}


}

/// @nodoc
abstract mixin class $PushPhoneRegistration$RequestCopyWith<$Res>  {
  factory $PushPhoneRegistration$RequestCopyWith(PushPhoneRegistration$Request value, $Res Function(PushPhoneRegistration$Request) _then) = _$PushPhoneRegistration$RequestCopyWithImpl;
@useResult
$Res call({
@JsonKey(required: true, disallowNullValue: true, fromJson: PushPhoneRegistration$Request._read_platform, toJson: PushPhoneRegistration$Request._write_platform) PushPhoneRegistrationPlatform platform,@JsonKey(required: true, disallowNullValue: true, fromJson: PushPhoneRegistration$Request._read_channel, toJson: PushPhoneRegistration$Request._write_channel) PushPhoneRegistrationChannel channel,@JsonKey(required: true, disallowNullValue: true) String token,@JsonKey(required: true, disallowNullValue: true) String locale,@JsonKey(required: true, disallowNullValue: true) String timezone
});




}
/// @nodoc
class _$PushPhoneRegistration$RequestCopyWithImpl<$Res>
    implements $PushPhoneRegistration$RequestCopyWith<$Res> {
  _$PushPhoneRegistration$RequestCopyWithImpl(this._self, this._then);

  final PushPhoneRegistration$Request _self;
  final $Res Function(PushPhoneRegistration$Request) _then;

/// Create a copy of PushPhoneRegistration$Request
/// with the given fields replaced by the non-null parameter values.
@pragma('vm:prefer-inline') @override $Res call({Object? platform = null,Object? channel = null,Object? token = null,Object? locale = null,Object? timezone = null,}) {
  return _then(PushPhoneRegistration$Request(
platform: null == platform ? _self.platform : platform // ignore: cast_nullable_to_non_nullable
as PushPhoneRegistrationPlatform,channel: null == channel ? _self.channel : channel // ignore: cast_nullable_to_non_nullable
as PushPhoneRegistrationChannel,token: null == token ? _self.token : token // ignore: cast_nullable_to_non_nullable
as String,locale: null == locale ? _self.locale : locale // ignore: cast_nullable_to_non_nullable
as String,timezone: null == timezone ? _self.timezone : timezone // ignore: cast_nullable_to_non_nullable
as String,
  ));
}

}


/// Adds pattern-matching-related methods to [PushPhoneRegistration$Request].
extension PushPhoneRegistration$RequestPatterns on PushPhoneRegistration$Request {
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
