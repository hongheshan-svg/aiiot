// GENERATED CODE - DO NOT MODIFY BY HAND
// coverage:ignore-file
// ignore_for_file: type=lint, type=warning, deprecated_member_use, deprecated_member_use_from_same_package
// ignore_for_file: unused_element, deprecated_member_use, deprecated_member_use_from_same_package, use_function_type_syntax_for_parameters, unnecessary_const, avoid_init_to_null, invalid_override_different_default_values_named, prefer_expression_function_bodies, annotate_overrides, invalid_annotation_target, unnecessary_question_mark

part of 'history_bucket.dart';

// **************************************************************************
// FreezedGenerator
// **************************************************************************

// GENERATED CODE - DO NOT MODIFY BY HAND
// dart format off
T _$identity<T>(T value) => value;
/// @nodoc
mixin _$HistoryBucket {


/// Create a copy of HistoryBucket
/// with the given fields replaced by the non-null parameter values.
@JsonKey(includeFromJson: false, includeToJson: false)
@pragma('vm:prefer-inline')
$HistoryBucketCopyWith<HistoryBucket> get copyWith => _$HistoryBucketCopyWithImpl<HistoryBucket>(this as HistoryBucket, _$identity);



@override
bool operator ==(Object other) {
  final _this = this as HistoryBucket;
  return identical(this, other) || (other.runtimeType == runtimeType&&other is HistoryBucket&&(identical(other.start, _this.start) || other.start == _this.start)&&(identical(other.count, _this.count) || other.count == _this.count)&&(identical(other.bad, _this.bad) || other.bad == _this.bad)&&(identical(other.min, _this.min) || other.min == _this.min)&&(identical(other.max, _this.max) || other.max == _this.max)&&(identical(other.avg, _this.avg) || other.avg == _this.avg)&&(identical(other.first, _this.first) || other.first == _this.first)&&(identical(other.last, _this.last) || other.last == _this.last)&&const DeepCollectionEquality().equals(other.additionalProperties, _this.additionalProperties));
}


@override
int get hashCode {
  final _this = this as HistoryBucket;
  return Object.hash(runtimeType,_this.start,_this.count,_this.bad,_this.min,_this.max,_this.avg,_this.first,_this.last,const DeepCollectionEquality().hash(_this.additionalProperties));
}

@override
String toString() {
  final _this = this as HistoryBucket;
  return 'HistoryBucket(start: ${_this.start}, count: ${_this.count}, bad: ${_this.bad}, min: ${_this.min}, max: ${_this.max}, avg: ${_this.avg}, first: ${_this.first}, last: ${_this.last}, additionalProperties: ${_this.additionalProperties})';
}


}

/// @nodoc
abstract mixin class $HistoryBucketCopyWith<$Res>  {
  factory $HistoryBucketCopyWith(HistoryBucket value, $Res Function(HistoryBucket) _then) = _$HistoryBucketCopyWithImpl;
@useResult
$Res call({
@JsonKey(required: true, disallowNullValue: true, fromJson: HistoryBucket._read_start, toJson: HistoryBucket._write_start) DateTime start,@JsonKey(required: true, disallowNullValue: true, fromJson: HistoryBucket._read_count, toJson: HistoryBucket._write_count) int count,@JsonKey(required: true, disallowNullValue: true, fromJson: HistoryBucket._read_bad, toJson: HistoryBucket._write_bad) int bad,@JsonKey(required: true) num? min,@JsonKey(required: true) num? max,@JsonKey(required: true) num? avg,@JsonKey(required: true) num? first,@JsonKey(required: true) num? last,@JsonKey(readValue: HistoryBucket._extras, fromJson: HistoryBucket._readExtras, includeToJson: false) Map<String, Object?> additionalProperties
});




}
/// @nodoc
class _$HistoryBucketCopyWithImpl<$Res>
    implements $HistoryBucketCopyWith<$Res> {
  _$HistoryBucketCopyWithImpl(this._self, this._then);

  final HistoryBucket _self;
  final $Res Function(HistoryBucket) _then;

/// Create a copy of HistoryBucket
/// with the given fields replaced by the non-null parameter values.
@pragma('vm:prefer-inline') @override $Res call({Object? start = null,Object? count = null,Object? bad = null,Object? min = freezed,Object? max = freezed,Object? avg = freezed,Object? first = freezed,Object? last = freezed,Object? additionalProperties = null,}) {
  return _then(HistoryBucket(
start: null == start ? _self.start : start // ignore: cast_nullable_to_non_nullable
as DateTime,count: null == count ? _self.count : count // ignore: cast_nullable_to_non_nullable
as int,bad: null == bad ? _self.bad : bad // ignore: cast_nullable_to_non_nullable
as int,min: freezed == min ? _self.min : min // ignore: cast_nullable_to_non_nullable
as num?,max: freezed == max ? _self.max : max // ignore: cast_nullable_to_non_nullable
as num?,avg: freezed == avg ? _self.avg : avg // ignore: cast_nullable_to_non_nullable
as num?,first: freezed == first ? _self.first : first // ignore: cast_nullable_to_non_nullable
as num?,last: freezed == last ? _self.last : last // ignore: cast_nullable_to_non_nullable
as num?,additionalProperties: null == additionalProperties ? _self.additionalProperties : additionalProperties // ignore: cast_nullable_to_non_nullable
as Map<String, Object?>,
  ));
}

}


/// Adds pattern-matching-related methods to [HistoryBucket].
extension HistoryBucketPatterns on HistoryBucket {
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
