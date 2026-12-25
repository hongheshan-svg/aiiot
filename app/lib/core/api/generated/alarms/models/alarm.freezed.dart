// GENERATED CODE - DO NOT MODIFY BY HAND
// coverage:ignore-file
// ignore_for_file: type=lint, type=warning, deprecated_member_use, deprecated_member_use_from_same_package
// ignore_for_file: unused_element, deprecated_member_use, deprecated_member_use_from_same_package, use_function_type_syntax_for_parameters, unnecessary_const, avoid_init_to_null, invalid_override_different_default_values_named, prefer_expression_function_bodies, annotate_overrides, invalid_annotation_target, unnecessary_question_mark

part of 'alarm.dart';

// **************************************************************************
// FreezedGenerator
// **************************************************************************

// GENERATED CODE - DO NOT MODIFY BY HAND
// dart format off
T _$identity<T>(T value) => value;
/// @nodoc
mixin _$Alarm {


/// Create a copy of Alarm
/// with the given fields replaced by the non-null parameter values.
@JsonKey(includeFromJson: false, includeToJson: false)
@pragma('vm:prefer-inline')
$AlarmCopyWith<Alarm> get copyWith => _$AlarmCopyWithImpl<Alarm>(this as Alarm, _$identity);



@override
bool operator ==(Object other) {
  final _this = this as Alarm;
  return identical(this, other) || (other.runtimeType == runtimeType&&other is Alarm&&(identical(other.id, _this.id) || other.id == _this.id)&&(identical(other.deviceId, _this.deviceId) || other.deviceId == _this.deviceId)&&(identical(other.deviceName, _this.deviceName) || other.deviceName == _this.deviceName)&&(identical(other.property, _this.property) || other.property == _this.property)&&(identical(other.propertyName, _this.propertyName) || other.propertyName == _this.propertyName)&&(identical(other.unit, _this.unit) || other.unit == _this.unit)&&(identical(other.severity, _this.severity) || other.severity == _this.severity)&&(identical(other.active, _this.active) || other.active == _this.active)&&(identical(other.value, _this.value) || other.value == _this.value)&&(identical(other.comparison, _this.comparison) || other.comparison == _this.comparison)&&(identical(other.threshold, _this.threshold) || other.threshold == _this.threshold)&&(identical(other.firstAt, _this.firstAt) || other.firstAt == _this.firstAt)&&(identical(other.lastAt, _this.lastAt) || other.lastAt == _this.lastAt)&&(identical(other.clearedAt, _this.clearedAt) || other.clearedAt == _this.clearedAt)&&(identical(other.acknowledgedAt, _this.acknowledgedAt) || other.acknowledgedAt == _this.acknowledgedAt)&&(identical(other.acknowledgedBy, _this.acknowledgedBy) || other.acknowledgedBy == _this.acknowledgedBy)&&const DeepCollectionEquality().equals(other.additionalProperties, _this.additionalProperties));
}


@override
int get hashCode {
  final _this = this as Alarm;
  return Object.hash(runtimeType,_this.id,_this.deviceId,_this.deviceName,_this.property,_this.propertyName,_this.unit,_this.severity,_this.active,_this.value,_this.comparison,_this.threshold,_this.firstAt,_this.lastAt,_this.clearedAt,_this.acknowledgedAt,_this.acknowledgedBy,const DeepCollectionEquality().hash(_this.additionalProperties));
}

@override
String toString() {
  final _this = this as Alarm;
  return 'Alarm(id: ${_this.id}, deviceId: ${_this.deviceId}, deviceName: ${_this.deviceName}, property: ${_this.property}, propertyName: ${_this.propertyName}, unit: ${_this.unit}, severity: ${_this.severity}, active: ${_this.active}, value: ${_this.value}, comparison: ${_this.comparison}, threshold: ${_this.threshold}, firstAt: ${_this.firstAt}, lastAt: ${_this.lastAt}, clearedAt: ${_this.clearedAt}, acknowledgedAt: ${_this.acknowledgedAt}, acknowledgedBy: ${_this.acknowledgedBy}, additionalProperties: ${_this.additionalProperties})';
}


}

/// @nodoc
abstract mixin class $AlarmCopyWith<$Res>  {
  factory $AlarmCopyWith(Alarm value, $Res Function(Alarm) _then) = _$AlarmCopyWithImpl;
@useResult
$Res call({
@JsonKey(required: true, disallowNullValue: true, fromJson: Alarm._read_id, toJson: Alarm._write_id) String id,@JsonKey(name: "device_id", required: true, disallowNullValue: true, fromJson: Alarm._read_deviceId, toJson: Alarm._write_deviceId) String deviceId,@JsonKey(name: "device_name", required: true, disallowNullValue: true) String deviceName,@JsonKey(required: true, disallowNullValue: true) String property,@JsonKey(name: "property_name", required: true, disallowNullValue: true) String propertyName,@JsonKey(required: true) String? unit,@JsonKey(required: true, disallowNullValue: true, fromJson: Alarm._read_severity, toJson: Alarm._write_severity) AlarmSeverity severity,@JsonKey(required: true, disallowNullValue: true) bool active,@JsonKey(required: true, disallowNullValue: true) num value,@JsonKey(required: true) String? comparison,@JsonKey(required: true) num? threshold,@JsonKey(name: "first_at", required: true, disallowNullValue: true, fromJson: Alarm._read_firstAt, toJson: Alarm._write_firstAt) DateTime firstAt,@JsonKey(name: "last_at", required: true, disallowNullValue: true, fromJson: Alarm._read_lastAt, toJson: Alarm._write_lastAt) DateTime lastAt,@JsonKey(name: "cleared_at", required: true, fromJson: Alarm._read_clearedAt, toJson: Alarm._write_clearedAt) DateTime? clearedAt,@JsonKey(name: "acknowledged_at", required: true, fromJson: Alarm._read_acknowledgedAt, toJson: Alarm._write_acknowledgedAt) DateTime? acknowledgedAt,@JsonKey(name: "acknowledged_by", required: true, fromJson: Alarm._read_acknowledgedBy, toJson: Alarm._write_acknowledgedBy) AlarmAcknowledgedBy? acknowledgedBy,@JsonKey(readValue: Alarm._extras, fromJson: Alarm._readExtras, includeToJson: false) Map<String, Object?> additionalProperties
});




}
/// @nodoc
class _$AlarmCopyWithImpl<$Res>
    implements $AlarmCopyWith<$Res> {
  _$AlarmCopyWithImpl(this._self, this._then);

  final Alarm _self;
  final $Res Function(Alarm) _then;

/// Create a copy of Alarm
/// with the given fields replaced by the non-null parameter values.
@pragma('vm:prefer-inline') @override $Res call({Object? id = null,Object? deviceId = null,Object? deviceName = null,Object? property = null,Object? propertyName = null,Object? unit = freezed,Object? severity = null,Object? active = null,Object? value = null,Object? comparison = freezed,Object? threshold = freezed,Object? firstAt = null,Object? lastAt = null,Object? clearedAt = freezed,Object? acknowledgedAt = freezed,Object? acknowledgedBy = freezed,Object? additionalProperties = null,}) {
  return _then(Alarm(
id: null == id ? _self.id : id // ignore: cast_nullable_to_non_nullable
as String,deviceId: null == deviceId ? _self.deviceId : deviceId // ignore: cast_nullable_to_non_nullable
as String,deviceName: null == deviceName ? _self.deviceName : deviceName // ignore: cast_nullable_to_non_nullable
as String,property: null == property ? _self.property : property // ignore: cast_nullable_to_non_nullable
as String,propertyName: null == propertyName ? _self.propertyName : propertyName // ignore: cast_nullable_to_non_nullable
as String,unit: freezed == unit ? _self.unit : unit // ignore: cast_nullable_to_non_nullable
as String?,severity: null == severity ? _self.severity : severity // ignore: cast_nullable_to_non_nullable
as AlarmSeverity,active: null == active ? _self.active : active // ignore: cast_nullable_to_non_nullable
as bool,value: null == value ? _self.value : value // ignore: cast_nullable_to_non_nullable
as num,comparison: freezed == comparison ? _self.comparison : comparison // ignore: cast_nullable_to_non_nullable
as String?,threshold: freezed == threshold ? _self.threshold : threshold // ignore: cast_nullable_to_non_nullable
as num?,firstAt: null == firstAt ? _self.firstAt : firstAt // ignore: cast_nullable_to_non_nullable
as DateTime,lastAt: null == lastAt ? _self.lastAt : lastAt // ignore: cast_nullable_to_non_nullable
as DateTime,clearedAt: freezed == clearedAt ? _self.clearedAt : clearedAt // ignore: cast_nullable_to_non_nullable
as DateTime?,acknowledgedAt: freezed == acknowledgedAt ? _self.acknowledgedAt : acknowledgedAt // ignore: cast_nullable_to_non_nullable
as DateTime?,acknowledgedBy: freezed == acknowledgedBy ? _self.acknowledgedBy : acknowledgedBy // ignore: cast_nullable_to_non_nullable
as AlarmAcknowledgedBy?,additionalProperties: null == additionalProperties ? _self.additionalProperties : additionalProperties // ignore: cast_nullable_to_non_nullable
as Map<String, Object?>,
  ));
}

}


/// Adds pattern-matching-related methods to [Alarm].
extension AlarmPatterns on Alarm {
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
