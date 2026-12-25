// GENERATED CODE - DO NOT MODIFY BY HAND
// coverage:ignore-file
// ignore_for_file: type=lint, type=warning, deprecated_member_use, deprecated_member_use_from_same_package
// ignore_for_file: unused_element, deprecated_member_use, deprecated_member_use_from_same_package, use_function_type_syntax_for_parameters, unnecessary_const, avoid_init_to_null, invalid_override_different_default_values_named, prefer_expression_function_bodies, annotate_overrides, invalid_annotation_target, unnecessary_question_mark

part of 'voice.dart';

// **************************************************************************
// FreezedGenerator
// **************************************************************************

// GENERATED CODE - DO NOT MODIFY BY HAND
// dart format off
T _$identity<T>(T value) => value;
/// @nodoc
mixin _$Voice {


/// Create a copy of Voice
/// with the given fields replaced by the non-null parameter values.
@JsonKey(includeFromJson: false, includeToJson: false)
@pragma('vm:prefer-inline')
$VoiceCopyWith<Voice> get copyWith => _$VoiceCopyWithImpl<Voice>(this as Voice, _$identity);



@override
bool operator ==(Object other) {
  final _this = this as Voice;
  return identical(this, other) || (other.runtimeType == runtimeType&&other is Voice&&(identical(other.id, _this.id) || other.id == _this.id)&&(identical(other.name, _this.name) || other.name == _this.name)&&(identical(other.gender, _this.gender) || other.gender == _this.gender)&&(identical(other.language, _this.language) || other.language == _this.language)&&(identical(other.sampleUrl, _this.sampleUrl) || other.sampleUrl == _this.sampleUrl)&&const DeepCollectionEquality().equals(other.tags, _this.tags)&&(identical(other.kind, _this.kind) || other.kind == _this.kind)&&(identical(other.status, _this.status) || other.status == _this.status)&&(identical(other.failureCode, _this.failureCode) || other.failureCode == _this.failureCode)&&(identical(other.consentedAt, _this.consentedAt) || other.consentedAt == _this.consentedAt)&&const DeepCollectionEquality().equals(other.additionalProperties, _this.additionalProperties));
}


@override
int get hashCode {
  final _this = this as Voice;
  return Object.hash(runtimeType,_this.id,_this.name,_this.gender,_this.language,_this.sampleUrl,const DeepCollectionEquality().hash(_this.tags),_this.kind,_this.status,_this.failureCode,_this.consentedAt,const DeepCollectionEquality().hash(_this.additionalProperties));
}

@override
String toString() {
  final _this = this as Voice;
  return 'Voice(id: ${_this.id}, name: ${_this.name}, gender: ${_this.gender}, language: ${_this.language}, sampleUrl: ${_this.sampleUrl}, tags: ${_this.tags}, kind: ${_this.kind}, status: ${_this.status}, failureCode: ${_this.failureCode}, consentedAt: ${_this.consentedAt}, additionalProperties: ${_this.additionalProperties})';
}


}

/// @nodoc
abstract mixin class $VoiceCopyWith<$Res>  {
  factory $VoiceCopyWith(Voice value, $Res Function(Voice) _then) = _$VoiceCopyWithImpl;
@useResult
$Res call({
@JsonKey(required: true, disallowNullValue: true, fromJson: Voice._read_id, toJson: Voice._write_id) String id,@JsonKey(required: true, disallowNullValue: true) String name,@JsonKey(required: true, disallowNullValue: true, fromJson: Voice._read_gender, toJson: Voice._write_gender) VoiceGender gender,@JsonKey(required: true, disallowNullValue: true) String language,@JsonKey(name: "sample_url", includeIfNull: false) String? sampleUrl,@JsonKey(required: true, disallowNullValue: true) List<String> tags,@JsonKey(required: true, disallowNullValue: true, fromJson: Voice._read_kind, toJson: Voice._write_kind) VoiceKind kind,@JsonKey(required: true, disallowNullValue: true, fromJson: Voice._read_status, toJson: Voice._write_status) VoiceStatus status,@JsonKey(name: "failure_code", includeIfNull: false, fromJson: Voice._read_failureCode, toJson: Voice._write_failureCode) VoiceFailureCode? failureCode,@JsonKey(name: "consented_at", includeIfNull: false, fromJson: Voice._read_consentedAt, toJson: Voice._write_consentedAt) DateTime? consentedAt,@JsonKey(readValue: Voice._extras, fromJson: Voice._readExtras, includeToJson: false) Map<String, Object?> additionalProperties
});




}
/// @nodoc
class _$VoiceCopyWithImpl<$Res>
    implements $VoiceCopyWith<$Res> {
  _$VoiceCopyWithImpl(this._self, this._then);

  final Voice _self;
  final $Res Function(Voice) _then;

/// Create a copy of Voice
/// with the given fields replaced by the non-null parameter values.
@pragma('vm:prefer-inline') @override $Res call({Object? id = null,Object? name = null,Object? gender = null,Object? language = null,Object? sampleUrl = freezed,Object? tags = null,Object? kind = null,Object? status = null,Object? failureCode = freezed,Object? consentedAt = freezed,Object? additionalProperties = null,}) {
  return _then(Voice(
id: null == id ? _self.id : id // ignore: cast_nullable_to_non_nullable
as String,name: null == name ? _self.name : name // ignore: cast_nullable_to_non_nullable
as String,gender: null == gender ? _self.gender : gender // ignore: cast_nullable_to_non_nullable
as VoiceGender,language: null == language ? _self.language : language // ignore: cast_nullable_to_non_nullable
as String,sampleUrl: freezed == sampleUrl ? _self.sampleUrl : sampleUrl // ignore: cast_nullable_to_non_nullable
as String?,tags: null == tags ? _self.tags : tags // ignore: cast_nullable_to_non_nullable
as List<String>,kind: null == kind ? _self.kind : kind // ignore: cast_nullable_to_non_nullable
as VoiceKind,status: null == status ? _self.status : status // ignore: cast_nullable_to_non_nullable
as VoiceStatus,failureCode: freezed == failureCode ? _self.failureCode : failureCode // ignore: cast_nullable_to_non_nullable
as VoiceFailureCode?,consentedAt: freezed == consentedAt ? _self.consentedAt : consentedAt // ignore: cast_nullable_to_non_nullable
as DateTime?,additionalProperties: null == additionalProperties ? _self.additionalProperties : additionalProperties // ignore: cast_nullable_to_non_nullable
as Map<String, Object?>,
  ));
}

}


/// Adds pattern-matching-related methods to [Voice].
extension VoicePatterns on Voice {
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
