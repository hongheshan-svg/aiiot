// GENERATED CODE - DO NOT MODIFY BY HAND
// coverage:ignore-file
// ignore_for_file: type=lint, type=warning, deprecated_member_use, deprecated_member_use_from_same_package
// ignore_for_file: unused_element, deprecated_member_use, deprecated_member_use_from_same_package, use_function_type_syntax_for_parameters, unnecessary_const, avoid_init_to_null, invalid_override_different_default_values_named, prefer_expression_function_bodies, annotate_overrides, invalid_annotation_target, unnecessary_question_mark

part of 'device_detail.dart';

// **************************************************************************
// FreezedGenerator
// **************************************************************************

// GENERATED CODE - DO NOT MODIFY BY HAND
// dart format off
T _$identity<T>(T value) => value;
/// @nodoc
mixin _$DeviceDetail {


/// Create a copy of DeviceDetail
/// with the given fields replaced by the non-null parameter values.
@JsonKey(includeFromJson: false, includeToJson: false)
@pragma('vm:prefer-inline')
$DeviceDetailCopyWith<DeviceDetail> get copyWith => _$DeviceDetailCopyWithImpl<DeviceDetail>(this as DeviceDetail, _$identity);



@override
bool operator ==(Object other) {
  final _this = this as DeviceDetail;
  return identical(this, other) || (other.runtimeType == runtimeType&&other is DeviceDetail&&(identical(other.id, _this.id) || other.id == _this.id)&&(identical(other.name, _this.name) || other.name == _this.name)&&(identical(other.status, _this.status) || other.status == _this.status)&&(identical(other.online, _this.online) || other.online == _this.online)&&(identical(other.lastSeenAt, _this.lastSeenAt) || other.lastSeenAt == _this.lastSeenAt)&&(identical(other.bindingRole, _this.bindingRole) || other.bindingRole == _this.bindingRole)&&(identical(other.product, _this.product) || other.product == _this.product)&&(identical(other.agent, _this.agent) || other.agent == _this.agent)&&(identical(other.voiceLock, _this.voiceLock) || other.voiceLock == _this.voiceLock)&&(identical(other.deviceKey, _this.deviceKey) || other.deviceKey == _this.deviceKey)&&(identical(other.serialNumber, _this.serialNumber) || other.serialNumber == _this.serialNumber)&&(identical(other.firmwareVersion, _this.firmwareVersion) || other.firmwareVersion == _this.firmwareVersion)&&(identical(other.boardType, _this.boardType) || other.boardType == _this.boardType)&&(identical(other.activatedAt, _this.activatedAt) || other.activatedAt == _this.activatedAt)&&(identical(other.createdAt, _this.createdAt) || other.createdAt == _this.createdAt)&&(identical(other.parentId, _this.parentId) || other.parentId == _this.parentId)&&(identical(other.address, _this.address) || other.address == _this.address)&&(identical(other.childCount, _this.childCount) || other.childCount == _this.childCount)&&(identical(other.display, _this.display) || other.display == _this.display)&&const DeepCollectionEquality().equals(other.values, _this.values)&&(identical(other.activeAlarms, _this.activeAlarms) || other.activeAlarms == _this.activeAlarms)&&(identical(other.alarmSeverity, _this.alarmSeverity) || other.alarmSeverity == _this.alarmSeverity)&&const DeepCollectionEquality().equals(other.properties, _this.properties)&&const DeepCollectionEquality().equals(other.additionalProperties, _this.additionalProperties));
}


@override
int get hashCode {
  final _this = this as DeviceDetail;
  return Object.hashAll([runtimeType,_this.id,_this.name,_this.status,_this.online,_this.lastSeenAt,_this.bindingRole,_this.product,_this.agent,_this.voiceLock,_this.deviceKey,_this.serialNumber,_this.firmwareVersion,_this.boardType,_this.activatedAt,_this.createdAt,_this.parentId,_this.address,_this.childCount,_this.display,const DeepCollectionEquality().hash(_this.values),_this.activeAlarms,_this.alarmSeverity,const DeepCollectionEquality().hash(_this.properties),const DeepCollectionEquality().hash(_this.additionalProperties)]);
}

@override
String toString() {
  final _this = this as DeviceDetail;
  return 'DeviceDetail(id: ${_this.id}, name: ${_this.name}, status: ${_this.status}, online: ${_this.online}, lastSeenAt: ${_this.lastSeenAt}, bindingRole: ${_this.bindingRole}, product: ${_this.product}, agent: ${_this.agent}, voiceLock: ${_this.voiceLock}, deviceKey: ${_this.deviceKey}, serialNumber: ${_this.serialNumber}, firmwareVersion: ${_this.firmwareVersion}, boardType: ${_this.boardType}, activatedAt: ${_this.activatedAt}, createdAt: ${_this.createdAt}, parentId: ${_this.parentId}, address: ${_this.address}, childCount: ${_this.childCount}, display: ${_this.display}, values: ${_this.values}, activeAlarms: ${_this.activeAlarms}, alarmSeverity: ${_this.alarmSeverity}, properties: ${_this.properties}, additionalProperties: ${_this.additionalProperties})';
}


}

/// @nodoc
abstract mixin class $DeviceDetailCopyWith<$Res>  {
  factory $DeviceDetailCopyWith(DeviceDetail value, $Res Function(DeviceDetail) _then) = _$DeviceDetailCopyWithImpl;
@useResult
$Res call({
@JsonKey(required: true, disallowNullValue: true, fromJson: DeviceDetail._read_id, toJson: DeviceDetail._write_id) String id,@JsonKey(required: true, disallowNullValue: true) String name,@JsonKey(required: true, disallowNullValue: true, fromJson: DeviceDetail._read_status, toJson: DeviceDetail._write_status) DeviceStatus status,@JsonKey(required: true, disallowNullValue: true) bool online,@JsonKey(name: "last_seen_at", includeIfNull: false, fromJson: DeviceDetail._read_lastSeenAt, toJson: DeviceDetail._write_lastSeenAt) DateTime? lastSeenAt,@JsonKey(name: "binding_role", required: true, disallowNullValue: true, fromJson: DeviceDetail._read_bindingRole, toJson: DeviceDetail._write_bindingRole) BindingRole bindingRole,@JsonKey(required: true, disallowNullValue: true) ProductSummary product,@JsonKey(includeIfNull: false) AgentSummary? agent,@JsonKey(name: "voice_lock", required: true, disallowNullValue: true, fromJson: DeviceDetail._read_voiceLock, toJson: DeviceDetail._write_voiceLock) VoiceLock voiceLock,@JsonKey(name: "device_key", includeIfNull: false) String? deviceKey,@JsonKey(name: "serial_number", includeIfNull: false) String? serialNumber,@JsonKey(name: "firmware_version", includeIfNull: false) String? firmwareVersion,@JsonKey(name: "board_type", includeIfNull: false) String? boardType,@JsonKey(name: "activated_at", includeIfNull: false, fromJson: DeviceDetail._read_activatedAt, toJson: DeviceDetail._write_activatedAt) DateTime? activatedAt,@JsonKey(name: "created_at", required: true, disallowNullValue: true, fromJson: DeviceDetail._read_createdAt, toJson: DeviceDetail._write_createdAt) DateTime createdAt,@JsonKey(name: "parent_id", includeIfNull: false) String? parentId,@JsonKey(includeIfNull: false) String? address,@JsonKey(name: "child_count", required: true, disallowNullValue: true, fromJson: DeviceDetail._read_childCount, toJson: DeviceDetail._write_childCount) int childCount,@JsonKey(required: true, disallowNullValue: true) ProductDisplay display,@JsonKey(required: true, disallowNullValue: true) List<LatestValue> values,@JsonKey(name: "active_alarms", required: true, disallowNullValue: true, fromJson: DeviceDetail._read_activeAlarms, toJson: DeviceDetail._write_activeAlarms) int activeAlarms,@JsonKey(name: "alarm_severity", includeIfNull: false, fromJson: DeviceDetail._read_alarmSeverity, toJson: DeviceDetail._write_alarmSeverity) DeviceAlarmSeverity? alarmSeverity,@JsonKey(required: true, disallowNullValue: true) List<ThingProperty> properties,@JsonKey(readValue: DeviceDetail._extras, fromJson: DeviceDetail._readExtras, includeToJson: false) Map<String, Object?> additionalProperties
});


$ProductSummaryCopyWith<$Res> get product;$AgentSummaryCopyWith<$Res>? get agent;$ProductDisplayCopyWith<$Res> get display;

}
/// @nodoc
class _$DeviceDetailCopyWithImpl<$Res>
    implements $DeviceDetailCopyWith<$Res> {
  _$DeviceDetailCopyWithImpl(this._self, this._then);

  final DeviceDetail _self;
  final $Res Function(DeviceDetail) _then;

/// Create a copy of DeviceDetail
/// with the given fields replaced by the non-null parameter values.
@pragma('vm:prefer-inline') @override $Res call({Object? id = null,Object? name = null,Object? status = null,Object? online = null,Object? lastSeenAt = freezed,Object? bindingRole = null,Object? product = null,Object? agent = freezed,Object? voiceLock = null,Object? deviceKey = freezed,Object? serialNumber = freezed,Object? firmwareVersion = freezed,Object? boardType = freezed,Object? activatedAt = freezed,Object? createdAt = null,Object? parentId = freezed,Object? address = freezed,Object? childCount = null,Object? display = null,Object? values = null,Object? activeAlarms = null,Object? alarmSeverity = freezed,Object? properties = null,Object? additionalProperties = null,}) {
  return _then(DeviceDetail(
id: null == id ? _self.id : id // ignore: cast_nullable_to_non_nullable
as String,name: null == name ? _self.name : name // ignore: cast_nullable_to_non_nullable
as String,status: null == status ? _self.status : status // ignore: cast_nullable_to_non_nullable
as DeviceStatus,online: null == online ? _self.online : online // ignore: cast_nullable_to_non_nullable
as bool,lastSeenAt: freezed == lastSeenAt ? _self.lastSeenAt : lastSeenAt // ignore: cast_nullable_to_non_nullable
as DateTime?,bindingRole: null == bindingRole ? _self.bindingRole : bindingRole // ignore: cast_nullable_to_non_nullable
as BindingRole,product: null == product ? _self.product : product // ignore: cast_nullable_to_non_nullable
as ProductSummary,agent: freezed == agent ? _self.agent : agent // ignore: cast_nullable_to_non_nullable
as AgentSummary?,voiceLock: null == voiceLock ? _self.voiceLock : voiceLock // ignore: cast_nullable_to_non_nullable
as VoiceLock,deviceKey: freezed == deviceKey ? _self.deviceKey : deviceKey // ignore: cast_nullable_to_non_nullable
as String?,serialNumber: freezed == serialNumber ? _self.serialNumber : serialNumber // ignore: cast_nullable_to_non_nullable
as String?,firmwareVersion: freezed == firmwareVersion ? _self.firmwareVersion : firmwareVersion // ignore: cast_nullable_to_non_nullable
as String?,boardType: freezed == boardType ? _self.boardType : boardType // ignore: cast_nullable_to_non_nullable
as String?,activatedAt: freezed == activatedAt ? _self.activatedAt : activatedAt // ignore: cast_nullable_to_non_nullable
as DateTime?,createdAt: null == createdAt ? _self.createdAt : createdAt // ignore: cast_nullable_to_non_nullable
as DateTime,parentId: freezed == parentId ? _self.parentId : parentId // ignore: cast_nullable_to_non_nullable
as String?,address: freezed == address ? _self.address : address // ignore: cast_nullable_to_non_nullable
as String?,childCount: null == childCount ? _self.childCount : childCount // ignore: cast_nullable_to_non_nullable
as int,display: null == display ? _self.display : display // ignore: cast_nullable_to_non_nullable
as ProductDisplay,values: null == values ? _self.values : values // ignore: cast_nullable_to_non_nullable
as List<LatestValue>,activeAlarms: null == activeAlarms ? _self.activeAlarms : activeAlarms // ignore: cast_nullable_to_non_nullable
as int,alarmSeverity: freezed == alarmSeverity ? _self.alarmSeverity : alarmSeverity // ignore: cast_nullable_to_non_nullable
as DeviceAlarmSeverity?,properties: null == properties ? _self.properties : properties // ignore: cast_nullable_to_non_nullable
as List<ThingProperty>,additionalProperties: null == additionalProperties ? _self.additionalProperties : additionalProperties // ignore: cast_nullable_to_non_nullable
as Map<String, Object?>,
  ));
}
/// Create a copy of DeviceDetail
/// with the given fields replaced by the non-null parameter values.
@override
@pragma('vm:prefer-inline')
$ProductSummaryCopyWith<$Res> get product {
  
  return $ProductSummaryCopyWith<$Res>(_self.product, (value) {
    return _then(_self.copyWith(product: value));
  });
}/// Create a copy of DeviceDetail
/// with the given fields replaced by the non-null parameter values.
@override
@pragma('vm:prefer-inline')
$AgentSummaryCopyWith<$Res>? get agent {
    if (_self.agent == null) {
    return null;
  }

  return $AgentSummaryCopyWith<$Res>(_self.agent!, (value) {
    return _then(_self.copyWith(agent: value));
  });
}/// Create a copy of DeviceDetail
/// with the given fields replaced by the non-null parameter values.
@override
@pragma('vm:prefer-inline')
$ProductDisplayCopyWith<$Res> get display {
  
  return $ProductDisplayCopyWith<$Res>(_self.display, (value) {
    return _then(_self.copyWith(display: value));
  });
}
}


/// Adds pattern-matching-related methods to [DeviceDetail].
extension DeviceDetailPatterns on DeviceDetail {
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
