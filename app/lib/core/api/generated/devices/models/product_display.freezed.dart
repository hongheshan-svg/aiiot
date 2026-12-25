// GENERATED CODE - DO NOT MODIFY BY HAND
// coverage:ignore-file
// ignore_for_file: type=lint, type=warning, deprecated_member_use, deprecated_member_use_from_same_package
// ignore_for_file: unused_element, deprecated_member_use, deprecated_member_use_from_same_package, use_function_type_syntax_for_parameters, unnecessary_const, avoid_init_to_null, invalid_override_different_default_values_named, prefer_expression_function_bodies, annotate_overrides, invalid_annotation_target, unnecessary_question_mark

part of 'product_display.dart';

// **************************************************************************
// FreezedGenerator
// **************************************************************************

// GENERATED CODE - DO NOT MODIFY BY HAND
// dart format off
T _$identity<T>(T value) => value;
/// @nodoc
mixin _$ProductDisplay {


/// Create a copy of ProductDisplay
/// with the given fields replaced by the non-null parameter values.
@JsonKey(includeFromJson: false, includeToJson: false)
@pragma('vm:prefer-inline')
$ProductDisplayCopyWith<ProductDisplay> get copyWith => _$ProductDisplayCopyWithImpl<ProductDisplay>(this as ProductDisplay, _$identity);



@override
bool operator ==(Object other) {
  final _this = this as ProductDisplay;
  return identical(this, other) || (other.runtimeType == runtimeType&&other is ProductDisplay&&(identical(other.module, _this.module) || other.module == _this.module)&&(identical(other.icon, _this.icon) || other.icon == _this.icon)&&(identical(other.accentColor, _this.accentColor) || other.accentColor == _this.accentColor)&&(identical(other.words, _this.words) || other.words == _this.words)&&const DeepCollectionEquality().equals(other.card, _this.card)&&const DeepCollectionEquality().equals(other.sections, _this.sections)&&const DeepCollectionEquality().equals(other.additionalProperties, _this.additionalProperties));
}


@override
int get hashCode {
  final _this = this as ProductDisplay;
  return Object.hash(runtimeType,_this.module,_this.icon,_this.accentColor,_this.words,const DeepCollectionEquality().hash(_this.card),const DeepCollectionEquality().hash(_this.sections),const DeepCollectionEquality().hash(_this.additionalProperties));
}

@override
String toString() {
  final _this = this as ProductDisplay;
  return 'ProductDisplay(module: ${_this.module}, icon: ${_this.icon}, accentColor: ${_this.accentColor}, words: ${_this.words}, card: ${_this.card}, sections: ${_this.sections}, additionalProperties: ${_this.additionalProperties})';
}


}

/// @nodoc
abstract mixin class $ProductDisplayCopyWith<$Res>  {
  factory $ProductDisplayCopyWith(ProductDisplay value, $Res Function(ProductDisplay) _then) = _$ProductDisplayCopyWithImpl;
@useResult
$Res call({
@JsonKey(required: true, disallowNullValue: true) String module,@JsonKey(required: true, disallowNullValue: true) String icon,@JsonKey(name: "accent_color", required: true) String? accentColor,@JsonKey(required: true, disallowNullValue: true) ProductWords words,@JsonKey(required: true, disallowNullValue: true) List<ThingProperty> card,@JsonKey(includeIfNull: false) List<DisplaySection>? sections,@JsonKey(readValue: ProductDisplay._extras, fromJson: ProductDisplay._readExtras, includeToJson: false) Map<String, Object?> additionalProperties
});


$ProductWordsCopyWith<$Res> get words;

}
/// @nodoc
class _$ProductDisplayCopyWithImpl<$Res>
    implements $ProductDisplayCopyWith<$Res> {
  _$ProductDisplayCopyWithImpl(this._self, this._then);

  final ProductDisplay _self;
  final $Res Function(ProductDisplay) _then;

/// Create a copy of ProductDisplay
/// with the given fields replaced by the non-null parameter values.
@pragma('vm:prefer-inline') @override $Res call({Object? module = null,Object? icon = null,Object? accentColor = freezed,Object? words = null,Object? card = null,Object? sections = freezed,Object? additionalProperties = null,}) {
  return _then(ProductDisplay(
module: null == module ? _self.module : module // ignore: cast_nullable_to_non_nullable
as String,icon: null == icon ? _self.icon : icon // ignore: cast_nullable_to_non_nullable
as String,accentColor: freezed == accentColor ? _self.accentColor : accentColor // ignore: cast_nullable_to_non_nullable
as String?,words: null == words ? _self.words : words // ignore: cast_nullable_to_non_nullable
as ProductWords,card: null == card ? _self.card : card // ignore: cast_nullable_to_non_nullable
as List<ThingProperty>,sections: freezed == sections ? _self.sections : sections // ignore: cast_nullable_to_non_nullable
as List<DisplaySection>?,additionalProperties: null == additionalProperties ? _self.additionalProperties : additionalProperties // ignore: cast_nullable_to_non_nullable
as Map<String, Object?>,
  ));
}
/// Create a copy of ProductDisplay
/// with the given fields replaced by the non-null parameter values.
@override
@pragma('vm:prefer-inline')
$ProductWordsCopyWith<$Res> get words {
  
  return $ProductWordsCopyWith<$Res>(_self.words, (value) {
    return _then(_self.copyWith(words: value));
  });
}
}


/// Adds pattern-matching-related methods to [ProductDisplay].
extension ProductDisplayPatterns on ProductDisplay {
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
