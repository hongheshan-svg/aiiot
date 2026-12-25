// GENERATED CODE - DO NOT MODIFY BY HAND
// coverage:ignore-file
// ignore_for_file: type=lint, type=warning, deprecated_member_use, deprecated_member_use_from_same_package
// ignore_for_file: unused_element, deprecated_member_use, deprecated_member_use_from_same_package, use_function_type_syntax_for_parameters, unnecessary_const, avoid_init_to_null, invalid_override_different_default_values_named, prefer_expression_function_bodies, annotate_overrides, invalid_annotation_target, unnecessary_question_mark

part of 'thing_property.dart';

// **************************************************************************
// FreezedGenerator
// **************************************************************************

// GENERATED CODE - DO NOT MODIFY BY HAND
// dart format off
T _$identity<T>(T value) => value;
/// @nodoc
mixin _$ThingProperty {


/// Create a copy of ThingProperty
/// with the given fields replaced by the non-null parameter values.
@JsonKey(includeFromJson: false, includeToJson: false)
@pragma('vm:prefer-inline')
$ThingPropertyCopyWith<ThingProperty> get copyWith => _$ThingPropertyCopyWithImpl<ThingProperty>(this as ThingProperty, _$identity);



@override
bool operator ==(Object other) {
  final _this = this as ThingProperty;
  return identical(this, other) || (other.runtimeType == runtimeType&&other is ThingProperty&&(identical(other.id, _this.id) || other.id == _this.id)&&(identical(other.name, _this.name) || other.name == _this.name)&&(identical(other.type, _this.type) || other.type == _this.type)&&(identical(other.access, _this.access) || other.access == _this.access)&&(identical(other.min, _this.min) || other.min == _this.min)&&(identical(other.max, _this.max) || other.max == _this.max)&&(identical(other.step, _this.step) || other.step == _this.step)&&(identical(other.unit, _this.unit) || other.unit == _this.unit)&&const DeepCollectionEquality().equals(other.options, _this.options)&&(identical(other.widget, _this.widget) || other.widget == _this.widget)&&(identical(other.confirm, _this.confirm) || other.confirm == _this.confirm)&&const DeepCollectionEquality().equals(other.additionalProperties, _this.additionalProperties));
}


@override
int get hashCode {
  final _this = this as ThingProperty;
  return Object.hash(runtimeType,_this.id,_this.name,_this.type,_this.access,_this.min,_this.max,_this.step,_this.unit,const DeepCollectionEquality().hash(_this.options),_this.widget,_this.confirm,const DeepCollectionEquality().hash(_this.additionalProperties));
}

@override
String toString() {
  final _this = this as ThingProperty;
  return 'ThingProperty(id: ${_this.id}, name: ${_this.name}, type: ${_this.type}, access: ${_this.access}, min: ${_this.min}, max: ${_this.max}, step: ${_this.step}, unit: ${_this.unit}, options: ${_this.options}, widget: ${_this.widget}, confirm: ${_this.confirm}, additionalProperties: ${_this.additionalProperties})';
}


}

/// @nodoc
abstract mixin class $ThingPropertyCopyWith<$Res>  {
  factory $ThingPropertyCopyWith(ThingProperty value, $Res Function(ThingProperty) _then) = _$ThingPropertyCopyWithImpl;
@useResult
$Res call({
@JsonKey(required: true, disallowNullValue: true) String id,@JsonKey(required: true, disallowNullValue: true) String name,@JsonKey(required: true, disallowNullValue: true, fromJson: ThingProperty._read_type, toJson: ThingProperty._write_type) ThingPropertyType type,@JsonKey(required: true, disallowNullValue: true, fromJson: ThingProperty._read_access, toJson: ThingProperty._write_access) ThingPropertyAccess access,@JsonKey(includeIfNull: false) num? min,@JsonKey(includeIfNull: false) num? max,@JsonKey(includeIfNull: false) num? step,@JsonKey(includeIfNull: false) String? unit,@JsonKey(includeIfNull: false) List<ThingPropertyOption>? options,@JsonKey(includeIfNull: false) String? widget,@JsonKey(includeIfNull: false) bool? confirm,@JsonKey(readValue: ThingProperty._extras, fromJson: ThingProperty._readExtras, includeToJson: false) Map<String, Object?> additionalProperties
});




}
/// @nodoc
class _$ThingPropertyCopyWithImpl<$Res>
    implements $ThingPropertyCopyWith<$Res> {
  _$ThingPropertyCopyWithImpl(this._self, this._then);

  final ThingProperty _self;
  final $Res Function(ThingProperty) _then;

/// Create a copy of ThingProperty
/// with the given fields replaced by the non-null parameter values.
@pragma('vm:prefer-inline') @override $Res call({Object? id = null,Object? name = null,Object? type = null,Object? access = null,Object? min = freezed,Object? max = freezed,Object? step = freezed,Object? unit = freezed,Object? options = freezed,Object? widget = freezed,Object? confirm = freezed,Object? additionalProperties = null,}) {
  return _then(ThingProperty(
id: null == id ? _self.id : id // ignore: cast_nullable_to_non_nullable
as String,name: null == name ? _self.name : name // ignore: cast_nullable_to_non_nullable
as String,type: null == type ? _self.type : type // ignore: cast_nullable_to_non_nullable
as ThingPropertyType,access: null == access ? _self.access : access // ignore: cast_nullable_to_non_nullable
as ThingPropertyAccess,min: freezed == min ? _self.min : min // ignore: cast_nullable_to_non_nullable
as num?,max: freezed == max ? _self.max : max // ignore: cast_nullable_to_non_nullable
as num?,step: freezed == step ? _self.step : step // ignore: cast_nullable_to_non_nullable
as num?,unit: freezed == unit ? _self.unit : unit // ignore: cast_nullable_to_non_nullable
as String?,options: freezed == options ? _self.options : options // ignore: cast_nullable_to_non_nullable
as List<ThingPropertyOption>?,widget: freezed == widget ? _self.widget : widget // ignore: cast_nullable_to_non_nullable
as String?,confirm: freezed == confirm ? _self.confirm : confirm // ignore: cast_nullable_to_non_nullable
as bool?,additionalProperties: null == additionalProperties ? _self.additionalProperties : additionalProperties // ignore: cast_nullable_to_non_nullable
as Map<String, Object?>,
  ));
}

}


/// Adds pattern-matching-related methods to [ThingProperty].
extension ThingPropertyPatterns on ThingProperty {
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
