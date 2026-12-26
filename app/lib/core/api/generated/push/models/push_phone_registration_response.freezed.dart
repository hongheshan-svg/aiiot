// GENERATED CODE - DO NOT MODIFY BY HAND
// coverage:ignore-file
// ignore_for_file: type=lint, type=warning, deprecated_member_use, deprecated_member_use_from_same_package
// ignore_for_file: unused_element, deprecated_member_use, deprecated_member_use_from_same_package, use_function_type_syntax_for_parameters, unnecessary_const, avoid_init_to_null, invalid_override_different_default_values_named, prefer_expression_function_bodies, annotate_overrides, invalid_annotation_target, unnecessary_question_mark

part of 'push_phone_registration_response.dart';

// **************************************************************************
// FreezedGenerator
// **************************************************************************

// GENERATED CODE - DO NOT MODIFY BY HAND
// dart format off
T _$identity<T>(T value) => value;
/// @nodoc
mixin _$PushPhoneRegistration$Response {


/// Create a copy of PushPhoneRegistration$Response
/// with the given fields replaced by the non-null parameter values.
@JsonKey(includeFromJson: false, includeToJson: false)
@pragma('vm:prefer-inline')
$PushPhoneRegistration$ResponseCopyWith<PushPhoneRegistration$Response> get copyWith => _$PushPhoneRegistration$ResponseCopyWithImpl<PushPhoneRegistration$Response>(this as PushPhoneRegistration$Response, _$identity);



@override
bool operator ==(Object other) {
  final _this = this as PushPhoneRegistration$Response;
  return identical(this, other) || (other.runtimeType == runtimeType&&other is PushPhoneRegistration$Response&&(identical(other.platform, _this.platform) || other.platform == _this.platform)&&(identical(other.channel, _this.channel) || other.channel == _this.channel)&&(identical(other.locale, _this.locale) || other.locale == _this.locale)&&(identical(other.timezone, _this.timezone) || other.timezone == _this.timezone));
}


@override
int get hashCode {
  final _this = this as PushPhoneRegistration$Response;
  return Object.hash(runtimeType,_this.platform,_this.channel,_this.locale,_this.timezone);
}

@override
String toString() {
  final _this = this as PushPhoneRegistration$Response;
  return 'PushPhoneRegistration\$Response(platform: ${_this.platform}, channel: ${_this.channel}, locale: ${_this.locale}, timezone: ${_this.timezone})';
}


}

/// @nodoc
abstract mixin class $PushPhoneRegistration$ResponseCopyWith<$Res>  {
  factory $PushPhoneRegistration$ResponseCopyWith(PushPhoneRegistration$Response value, $Res Function(PushPhoneRegistration$Response) _then) = _$PushPhoneRegistration$ResponseCopyWithImpl;
@useResult
$Res call({
@JsonKey(required: true, disallowNullValue: true, fromJson: PushPhoneRegistration$Response._read_platform, toJson: PushPhoneRegistration$Response._write_platform) PushPhoneRegistrationPlatform platform,@JsonKey(required: true, disallowNullValue: true, fromJson: PushPhoneRegistration$Response._read_channel, toJson: PushPhoneRegistration$Response._write_channel) PushPhoneRegistrationChannel channel,@JsonKey(required: true, disallowNullValue: true) String locale,@JsonKey(required: true, disallowNullValue: true) String timezone
});




}
/// @nodoc
class _$PushPhoneRegistration$ResponseCopyWithImpl<$Res>
    implements $PushPhoneRegistration$ResponseCopyWith<$Res> {
  _$PushPhoneRegistration$ResponseCopyWithImpl(this._self, this._then);

  final PushPhoneRegistration$Response _self;
  final $Res Function(PushPhoneRegistration$Response) _then;

/// Create a copy of PushPhoneRegistration$Response
/// with the given fields replaced by the non-null parameter values.
@pragma('vm:prefer-inline') @override $Res call({Object? platform = null,Object? channel = null,Object? locale = null,Object? timezone = null,}) {
  return _then(PushPhoneRegistration$Response(
platform: null == platform ? _self.platform : platform // ignore: cast_nullable_to_non_nullable
as PushPhoneRegistrationPlatform,channel: null == channel ? _self.channel : channel // ignore: cast_nullable_to_non_nullable
as PushPhoneRegistrationChannel,locale: null == locale ? _self.locale : locale // ignore: cast_nullable_to_non_nullable
as String,timezone: null == timezone ? _self.timezone : timezone // ignore: cast_nullable_to_non_nullable
as String,
  ));
}

}


/// Adds pattern-matching-related methods to [PushPhoneRegistration$Response].
extension PushPhoneRegistration$ResponsePatterns on PushPhoneRegistration$Response {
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
