// GENERATED CODE - DO NOT MODIFY BY HAND
// coverage:ignore-file
// ignore_for_file: type=lint, type=warning, deprecated_member_use, deprecated_member_use_from_same_package
// ignore_for_file: unused_element, deprecated_member_use, deprecated_member_use_from_same_package, use_function_type_syntax_for_parameters, unnecessary_const, avoid_init_to_null, invalid_override_different_default_values_named, prefer_expression_function_bodies, annotate_overrides, invalid_annotation_target, unnecessary_question_mark

part of 'latest_value.dart';

// **************************************************************************
// FreezedGenerator
// **************************************************************************

// GENERATED CODE - DO NOT MODIFY BY HAND
// dart format off
T _$identity<T>(T value) => value;
/// @nodoc
mixin _$LatestValue {


/// Create a copy of LatestValue
/// with the given fields replaced by the non-null parameter values.
@JsonKey(includeFromJson: false, includeToJson: false)
@pragma('vm:prefer-inline')
$LatestValueCopyWith<LatestValue> get copyWith => _$LatestValueCopyWithImpl<LatestValue>(this as LatestValue, _$identity);



@override
bool operator ==(Object other) {
  final _this = this as LatestValue;
  return identical(this, other) || (other.runtimeType == runtimeType&&other is LatestValue&&(identical(other.property, _this.property) || other.property == _this.property)&&const DeepCollectionEquality().equals(other.value, _this.value)&&(identical(other.at, _this.at) || other.at == _this.at)&&(identical(other.quality, _this.quality) || other.quality == _this.quality)&&const DeepCollectionEquality().equals(other.additionalProperties, _this.additionalProperties));
}


@override
int get hashCode {
  final _this = this as LatestValue;
  return Object.hash(runtimeType,_this.property,const DeepCollectionEquality().hash(_this.value),_this.at,_this.quality,const DeepCollectionEquality().hash(_this.additionalProperties));
}

@override
String toString() {
  final _this = this as LatestValue;
  return 'LatestValue(property: ${_this.property}, value: ${_this.value}, at: ${_this.at}, quality: ${_this.quality}, additionalProperties: ${_this.additionalProperties})';
}


}

/// @nodoc
abstract mixin class $LatestValueCopyWith<$Res>  {
  factory $LatestValueCopyWith(LatestValue value, $Res Function(LatestValue) _then) = _$LatestValueCopyWithImpl;
@useResult
$Res call({
@JsonKey(required: true, disallowNullValue: true) String property,@JsonKey(required: true) Object? value,@JsonKey(required: true, disallowNullValue: true, fromJson: LatestValue._read_at, toJson: LatestValue._write_at) DateTime at,@JsonKey(required: true, disallowNullValue: true) String quality,@JsonKey(readValue: LatestValue._extras, fromJson: LatestValue._readExtras, includeToJson: false) Map<String, Object?> additionalProperties
});




}
/// @nodoc
class _$LatestValueCopyWithImpl<$Res>
    implements $LatestValueCopyWith<$Res> {
  _$LatestValueCopyWithImpl(this._self, this._then);

  final LatestValue _self;
  final $Res Function(LatestValue) _then;

/// Create a copy of LatestValue
/// with the given fields replaced by the non-null parameter values.
@pragma('vm:prefer-inline') @override $Res call({Object? property = null,Object? value = freezed,Object? at = null,Object? quality = null,Object? additionalProperties = null,}) {
  return _then(LatestValue(
property: null == property ? _self.property : property // ignore: cast_nullable_to_non_nullable
as String,value: freezed == value ? _self.value : value ,at: null == at ? _self.at : at // ignore: cast_nullable_to_non_nullable
as DateTime,quality: null == quality ? _self.quality : quality // ignore: cast_nullable_to_non_nullable
as String,additionalProperties: null == additionalProperties ? _self.additionalProperties : additionalProperties // ignore: cast_nullable_to_non_nullable
as Map<String, Object?>,
  ));
}

}


/// Adds pattern-matching-related methods to [LatestValue].
extension LatestValuePatterns on LatestValue {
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
