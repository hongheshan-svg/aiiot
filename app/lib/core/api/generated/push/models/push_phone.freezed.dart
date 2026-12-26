// GENERATED CODE - DO NOT MODIFY BY HAND
// coverage:ignore-file
// ignore_for_file: type=lint, type=warning, deprecated_member_use, deprecated_member_use_from_same_package
// ignore_for_file: unused_element, deprecated_member_use, deprecated_member_use_from_same_package, use_function_type_syntax_for_parameters, unnecessary_const, avoid_init_to_null, invalid_override_different_default_values_named, prefer_expression_function_bodies, annotate_overrides, invalid_annotation_target, unnecessary_question_mark

part of 'push_phone.dart';

// **************************************************************************
// FreezedGenerator
// **************************************************************************

// GENERATED CODE - DO NOT MODIFY BY HAND
// dart format off
T _$identity<T>(T value) => value;
/// @nodoc
mixin _$PushPhone {


/// Create a copy of PushPhone
/// with the given fields replaced by the non-null parameter values.
@JsonKey(includeFromJson: false, includeToJson: false)
@pragma('vm:prefer-inline')
$PushPhoneCopyWith<PushPhone> get copyWith => _$PushPhoneCopyWithImpl<PushPhone>(this as PushPhone, _$identity);



@override
bool operator ==(Object other) {
  final _this = this as PushPhone;
  return identical(this, other) || (other.runtimeType == runtimeType&&other is PushPhone&&(identical(other.installationId, _this.installationId) || other.installationId == _this.installationId)&&(identical(other.platform, _this.platform) || other.platform == _this.platform)&&(identical(other.channel, _this.channel) || other.channel == _this.channel)&&(identical(other.locale, _this.locale) || other.locale == _this.locale)&&(identical(other.timezone, _this.timezone) || other.timezone == _this.timezone)&&(identical(other.lastSeenAt, _this.lastSeenAt) || other.lastSeenAt == _this.lastSeenAt));
}


@override
int get hashCode {
  final _this = this as PushPhone;
  return Object.hash(runtimeType,_this.installationId,_this.platform,_this.channel,_this.locale,_this.timezone,_this.lastSeenAt);
}

@override
String toString() {
  final _this = this as PushPhone;
  return 'PushPhone(installationId: ${_this.installationId}, platform: ${_this.platform}, channel: ${_this.channel}, locale: ${_this.locale}, timezone: ${_this.timezone}, lastSeenAt: ${_this.lastSeenAt})';
}


}

/// @nodoc
abstract mixin class $PushPhoneCopyWith<$Res>  {
  factory $PushPhoneCopyWith(PushPhone value, $Res Function(PushPhone) _then) = _$PushPhoneCopyWithImpl;
@useResult
$Res call({
@JsonKey(name: "installation_id", required: true, disallowNullValue: true) String installationId,@JsonKey(required: true, disallowNullValue: true, fromJson: PushPhone._read_platform, toJson: PushPhone._write_platform) PushPhonePlatform platform,@JsonKey(required: true, disallowNullValue: true, fromJson: PushPhone._read_channel, toJson: PushPhone._write_channel) PushPhoneChannel channel,@JsonKey(required: true, disallowNullValue: true) String locale,@JsonKey(required: true, disallowNullValue: true) String timezone,@JsonKey(name: "last_seen_at", required: true, disallowNullValue: true, fromJson: PushPhone._read_lastSeenAt, toJson: PushPhone._write_lastSeenAt) DateTime lastSeenAt
});




}
/// @nodoc
class _$PushPhoneCopyWithImpl<$Res>
    implements $PushPhoneCopyWith<$Res> {
  _$PushPhoneCopyWithImpl(this._self, this._then);

  final PushPhone _self;
  final $Res Function(PushPhone) _then;

/// Create a copy of PushPhone
/// with the given fields replaced by the non-null parameter values.
@pragma('vm:prefer-inline') @override $Res call({Object? installationId = null,Object? platform = null,Object? channel = null,Object? locale = null,Object? timezone = null,Object? lastSeenAt = null,}) {
  return _then(PushPhone(
installationId: null == installationId ? _self.installationId : installationId // ignore: cast_nullable_to_non_nullable
as String,platform: null == platform ? _self.platform : platform // ignore: cast_nullable_to_non_nullable
as PushPhonePlatform,channel: null == channel ? _self.channel : channel // ignore: cast_nullable_to_non_nullable
as PushPhoneChannel,locale: null == locale ? _self.locale : locale // ignore: cast_nullable_to_non_nullable
as String,timezone: null == timezone ? _self.timezone : timezone // ignore: cast_nullable_to_non_nullable
as String,lastSeenAt: null == lastSeenAt ? _self.lastSeenAt : lastSeenAt // ignore: cast_nullable_to_non_nullable
as DateTime,
  ));
}

}


/// Adds pattern-matching-related methods to [PushPhone].
extension PushPhonePatterns on PushPhone {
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
