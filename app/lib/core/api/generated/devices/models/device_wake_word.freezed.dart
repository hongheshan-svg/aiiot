// GENERATED CODE - DO NOT MODIFY BY HAND
// coverage:ignore-file
// ignore_for_file: type=lint, type=warning, deprecated_member_use, deprecated_member_use_from_same_package
// ignore_for_file: unused_element, deprecated_member_use, deprecated_member_use_from_same_package, use_function_type_syntax_for_parameters, unnecessary_const, avoid_init_to_null, invalid_override_different_default_values_named, prefer_expression_function_bodies, annotate_overrides, invalid_annotation_target, unnecessary_question_mark

part of 'device_wake_word.dart';

// **************************************************************************
// FreezedGenerator
// **************************************************************************

// GENERATED CODE - DO NOT MODIFY BY HAND
// dart format off
T _$identity<T>(T value) => value;
/// @nodoc
mixin _$DeviceWakeWord {


/// Create a copy of DeviceWakeWord
/// with the given fields replaced by the non-null parameter values.
@JsonKey(includeFromJson: false, includeToJson: false)
@pragma('vm:prefer-inline')
$DeviceWakeWordCopyWith<DeviceWakeWord> get copyWith => _$DeviceWakeWordCopyWithImpl<DeviceWakeWord>(this as DeviceWakeWord, _$identity);



@override
bool operator ==(Object other) {
  final _this = this as DeviceWakeWord;
  return identical(this, other) || (other.runtimeType == runtimeType&&other is DeviceWakeWord&&(identical(other.phrase, _this.phrase) || other.phrase == _this.phrase)&&(identical(other.language, _this.language) || other.language == _this.language)&&(identical(other.sensitivity, _this.sensitivity) || other.sensitivity == _this.sensitivity)&&(identical(other.chosen, _this.chosen) || other.chosen == _this.chosen)&&(identical(other.default2, _this.default2) || other.default2 == _this.default2)&&(identical(other.appliedToDevice, _this.appliedToDevice) || other.appliedToDevice == _this.appliedToDevice)&&(identical(other.recording, _this.recording) || other.recording == _this.recording)&&(identical(other.secondCheck, _this.secondCheck) || other.secondCheck == _this.secondCheck)&&const DeepCollectionEquality().equals(other.additionalProperties, _this.additionalProperties));
}


@override
int get hashCode {
  final _this = this as DeviceWakeWord;
  return Object.hash(runtimeType,_this.phrase,_this.language,_this.sensitivity,_this.chosen,_this.default2,_this.appliedToDevice,_this.recording,_this.secondCheck,const DeepCollectionEquality().hash(_this.additionalProperties));
}

@override
String toString() {
  final _this = this as DeviceWakeWord;
  return 'DeviceWakeWord(phrase: ${_this.phrase}, language: ${_this.language}, sensitivity: ${_this.sensitivity}, chosen: ${_this.chosen}, default2: ${_this.default2}, appliedToDevice: ${_this.appliedToDevice}, recording: ${_this.recording}, secondCheck: ${_this.secondCheck}, additionalProperties: ${_this.additionalProperties})';
}


}

/// @nodoc
abstract mixin class $DeviceWakeWordCopyWith<$Res>  {
  factory $DeviceWakeWordCopyWith(DeviceWakeWord value, $Res Function(DeviceWakeWord) _then) = _$DeviceWakeWordCopyWithImpl;
@useResult
$Res call({
@JsonKey(required: true) String? phrase,@JsonKey(required: true) String? language,@JsonKey(required: true, disallowNullValue: true, fromJson: DeviceWakeWord._read_sensitivity, toJson: DeviceWakeWord._write_sensitivity) DeviceWakeWordSensitivity sensitivity,@JsonKey(required: true, fromJson: DeviceWakeWord._read_chosen, toJson: DeviceWakeWord._write_chosen) DeviceWakeWordChosen? chosen,@JsonKey(name: "default", required: true, disallowNullValue: true, fromJson: DeviceWakeWord._read_default2, toJson: DeviceWakeWord._write_default2) DeviceWakeWordDefault default2,@JsonKey(name: "applied_to_device", required: true, disallowNullValue: true) bool appliedToDevice,@JsonKey(required: true, disallowNullValue: true) WakeRecording recording,@JsonKey(name: "second_check", required: true, disallowNullValue: true) WakeCheck secondCheck,@JsonKey(readValue: DeviceWakeWord._extras, fromJson: DeviceWakeWord._readExtras, includeToJson: false) Map<String, Object?> additionalProperties
});


$WakeRecordingCopyWith<$Res> get recording;$WakeCheckCopyWith<$Res> get secondCheck;

}
/// @nodoc
class _$DeviceWakeWordCopyWithImpl<$Res>
    implements $DeviceWakeWordCopyWith<$Res> {
  _$DeviceWakeWordCopyWithImpl(this._self, this._then);

  final DeviceWakeWord _self;
  final $Res Function(DeviceWakeWord) _then;

/// Create a copy of DeviceWakeWord
/// with the given fields replaced by the non-null parameter values.
@pragma('vm:prefer-inline') @override $Res call({Object? phrase = freezed,Object? language = freezed,Object? sensitivity = null,Object? chosen = freezed,Object? default2 = null,Object? appliedToDevice = null,Object? recording = null,Object? secondCheck = null,Object? additionalProperties = null,}) {
  return _then(DeviceWakeWord(
phrase: freezed == phrase ? _self.phrase : phrase // ignore: cast_nullable_to_non_nullable
as String?,language: freezed == language ? _self.language : language // ignore: cast_nullable_to_non_nullable
as String?,sensitivity: null == sensitivity ? _self.sensitivity : sensitivity // ignore: cast_nullable_to_non_nullable
as DeviceWakeWordSensitivity,chosen: freezed == chosen ? _self.chosen : chosen // ignore: cast_nullable_to_non_nullable
as DeviceWakeWordChosen?,default2: null == default2 ? _self.default2 : default2 // ignore: cast_nullable_to_non_nullable
as DeviceWakeWordDefault,appliedToDevice: null == appliedToDevice ? _self.appliedToDevice : appliedToDevice // ignore: cast_nullable_to_non_nullable
as bool,recording: null == recording ? _self.recording : recording // ignore: cast_nullable_to_non_nullable
as WakeRecording,secondCheck: null == secondCheck ? _self.secondCheck : secondCheck // ignore: cast_nullable_to_non_nullable
as WakeCheck,additionalProperties: null == additionalProperties ? _self.additionalProperties : additionalProperties // ignore: cast_nullable_to_non_nullable
as Map<String, Object?>,
  ));
}
/// Create a copy of DeviceWakeWord
/// with the given fields replaced by the non-null parameter values.
@override
@pragma('vm:prefer-inline')
$WakeRecordingCopyWith<$Res> get recording {
  
  return $WakeRecordingCopyWith<$Res>(_self.recording, (value) {
    return _then(_self.copyWith(recording: value));
  });
}/// Create a copy of DeviceWakeWord
/// with the given fields replaced by the non-null parameter values.
@override
@pragma('vm:prefer-inline')
$WakeCheckCopyWith<$Res> get secondCheck {
  
  return $WakeCheckCopyWith<$Res>(_self.secondCheck, (value) {
    return _then(_self.copyWith(secondCheck: value));
  });
}
}


/// Adds pattern-matching-related methods to [DeviceWakeWord].
extension DeviceWakeWordPatterns on DeviceWakeWord {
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
