// GENERATED CODE - DO NOT MODIFY BY HAND
// coverage:ignore-file
// ignore_for_file: type=lint, type=warning, deprecated_member_use, deprecated_member_use_from_same_package
// ignore_for_file: unused_element, deprecated_member_use, deprecated_member_use_from_same_package, use_function_type_syntax_for_parameters, unnecessary_const, avoid_init_to_null, invalid_override_different_default_values_named, prefer_expression_function_bodies, annotate_overrides, invalid_annotation_target, unnecessary_question_mark

part of 'clone_voice_request.dart';

// **************************************************************************
// FreezedGenerator
// **************************************************************************

// GENERATED CODE - DO NOT MODIFY BY HAND
// dart format off
T _$identity<T>(T value) => value;
/// @nodoc
mixin _$CloneVoiceRequest {


/// Create a copy of CloneVoiceRequest
/// with the given fields replaced by the non-null parameter values.
@JsonKey(includeFromJson: false, includeToJson: false)
@pragma('vm:prefer-inline')
$CloneVoiceRequestCopyWith<CloneVoiceRequest> get copyWith => _$CloneVoiceRequestCopyWithImpl<CloneVoiceRequest>(this as CloneVoiceRequest, _$identity);



@override
bool operator ==(Object other) {
  final _this = this as CloneVoiceRequest;
  return identical(this, other) || (other.runtimeType == runtimeType&&other is CloneVoiceRequest&&(identical(other.audio, _this.audio) || other.audio == _this.audio)&&(identical(other.name, _this.name) || other.name == _this.name)&&(identical(other.language, _this.language) || other.language == _this.language)&&(identical(other.consent, _this.consent) || other.consent == _this.consent)&&const DeepCollectionEquality().equals(other.additionalProperties, _this.additionalProperties));
}


@override
int get hashCode {
  final _this = this as CloneVoiceRequest;
  return Object.hash(runtimeType,_this.audio,_this.name,_this.language,_this.consent,const DeepCollectionEquality().hash(_this.additionalProperties));
}

@override
String toString() {
  final _this = this as CloneVoiceRequest;
  return 'CloneVoiceRequest(audio: ${_this.audio}, name: ${_this.name}, language: ${_this.language}, consent: ${_this.consent}, additionalProperties: ${_this.additionalProperties})';
}


}

/// @nodoc
abstract mixin class $CloneVoiceRequestCopyWith<$Res>  {
  factory $CloneVoiceRequestCopyWith(CloneVoiceRequest value, $Res Function(CloneVoiceRequest) _then) = _$CloneVoiceRequestCopyWithImpl;
@useResult
$Res call({
@JsonKey(required: true, disallowNullValue: true) String audio,@JsonKey(required: true, disallowNullValue: true) String name,@JsonKey(required: true, disallowNullValue: true) String language,@JsonKey(required: true, disallowNullValue: true) bool consent,@JsonKey(readValue: CloneVoiceRequest._extras, fromJson: CloneVoiceRequest._readExtras, includeToJson: false) Map<String, Object?> additionalProperties
});




}
/// @nodoc
class _$CloneVoiceRequestCopyWithImpl<$Res>
    implements $CloneVoiceRequestCopyWith<$Res> {
  _$CloneVoiceRequestCopyWithImpl(this._self, this._then);

  final CloneVoiceRequest _self;
  final $Res Function(CloneVoiceRequest) _then;

/// Create a copy of CloneVoiceRequest
/// with the given fields replaced by the non-null parameter values.
@pragma('vm:prefer-inline') @override $Res call({Object? audio = null,Object? name = null,Object? language = null,Object? consent = null,Object? additionalProperties = null,}) {
  return _then(CloneVoiceRequest(
audio: null == audio ? _self.audio : audio // ignore: cast_nullable_to_non_nullable
as String,name: null == name ? _self.name : name // ignore: cast_nullable_to_non_nullable
as String,language: null == language ? _self.language : language // ignore: cast_nullable_to_non_nullable
as String,consent: null == consent ? _self.consent : consent // ignore: cast_nullable_to_non_nullable
as bool,additionalProperties: null == additionalProperties ? _self.additionalProperties : additionalProperties // ignore: cast_nullable_to_non_nullable
as Map<String, Object?>,
  ));
}

}


/// Adds pattern-matching-related methods to [CloneVoiceRequest].
extension CloneVoiceRequestPatterns on CloneVoiceRequest {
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
