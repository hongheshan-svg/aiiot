// GENERATED CODE - DO NOT MODIFY BY HAND
// coverage:ignore-file
// ignore_for_file: type=lint, type=warning, deprecated_member_use, deprecated_member_use_from_same_package
// ignore_for_file: unused_element, deprecated_member_use, deprecated_member_use_from_same_package, use_function_type_syntax_for_parameters, unnecessary_const, avoid_init_to_null, invalid_override_different_default_values_named, prefer_expression_function_bodies, annotate_overrides, invalid_annotation_target, unnecessary_question_mark

part of 'product_words.dart';

// **************************************************************************
// FreezedGenerator
// **************************************************************************

// GENERATED CODE - DO NOT MODIFY BY HAND
// dart format off
T _$identity<T>(T value) => value;
/// @nodoc
mixin _$ProductWords {


/// Create a copy of ProductWords
/// with the given fields replaced by the non-null parameter values.
@JsonKey(includeFromJson: false, includeToJson: false)
@pragma('vm:prefer-inline')
$ProductWordsCopyWith<ProductWords> get copyWith => _$ProductWordsCopyWithImpl<ProductWords>(this as ProductWords, _$identity);



@override
bool operator ==(Object other) {
  final _this = this as ProductWords;
  return identical(this, other) || (other.runtimeType == runtimeType&&other is ProductWords&&(identical(other.thing, _this.thing) || other.thing == _this.thing)&&(identical(other.bind, _this.bind) || other.bind == _this.bind)&&(identical(other.unbind, _this.unbind) || other.unbind == _this.unbind)&&const DeepCollectionEquality().equals(other.additionalProperties, _this.additionalProperties));
}


@override
int get hashCode {
  final _this = this as ProductWords;
  return Object.hash(runtimeType,_this.thing,_this.bind,_this.unbind,const DeepCollectionEquality().hash(_this.additionalProperties));
}

@override
String toString() {
  final _this = this as ProductWords;
  return 'ProductWords(thing: ${_this.thing}, bind: ${_this.bind}, unbind: ${_this.unbind}, additionalProperties: ${_this.additionalProperties})';
}


}

/// @nodoc
abstract mixin class $ProductWordsCopyWith<$Res>  {
  factory $ProductWordsCopyWith(ProductWords value, $Res Function(ProductWords) _then) = _$ProductWordsCopyWithImpl;
@useResult
$Res call({
@JsonKey(required: true, disallowNullValue: true) String thing,@JsonKey(required: true, disallowNullValue: true) String bind,@JsonKey(required: true, disallowNullValue: true) String unbind,@JsonKey(readValue: ProductWords._extras, fromJson: ProductWords._readExtras, includeToJson: false) Map<String, Object?> additionalProperties
});




}
/// @nodoc
class _$ProductWordsCopyWithImpl<$Res>
    implements $ProductWordsCopyWith<$Res> {
  _$ProductWordsCopyWithImpl(this._self, this._then);

  final ProductWords _self;
  final $Res Function(ProductWords) _then;

/// Create a copy of ProductWords
/// with the given fields replaced by the non-null parameter values.
@pragma('vm:prefer-inline') @override $Res call({Object? thing = null,Object? bind = null,Object? unbind = null,Object? additionalProperties = null,}) {
  return _then(ProductWords(
thing: null == thing ? _self.thing : thing // ignore: cast_nullable_to_non_nullable
as String,bind: null == bind ? _self.bind : bind // ignore: cast_nullable_to_non_nullable
as String,unbind: null == unbind ? _self.unbind : unbind // ignore: cast_nullable_to_non_nullable
as String,additionalProperties: null == additionalProperties ? _self.additionalProperties : additionalProperties // ignore: cast_nullable_to_non_nullable
as Map<String, Object?>,
  ));
}

}


/// Adds pattern-matching-related methods to [ProductWords].
extension ProductWordsPatterns on ProductWords {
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
