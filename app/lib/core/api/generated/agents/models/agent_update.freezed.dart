// GENERATED CODE - DO NOT MODIFY BY HAND
// coverage:ignore-file
// ignore_for_file: type=lint, type=warning, deprecated_member_use, deprecated_member_use_from_same_package
// ignore_for_file: unused_element, deprecated_member_use, deprecated_member_use_from_same_package, use_function_type_syntax_for_parameters, unnecessary_const, avoid_init_to_null, invalid_override_different_default_values_named, prefer_expression_function_bodies, annotate_overrides, invalid_annotation_target, unnecessary_question_mark

part of 'agent_update.dart';

// **************************************************************************
// FreezedGenerator
// **************************************************************************

// GENERATED CODE - DO NOT MODIFY BY HAND
// dart format off
T _$identity<T>(T value) => value;
/// @nodoc
mixin _$AgentUpdate {


/// Create a copy of AgentUpdate
/// with the given fields replaced by the non-null parameter values.
@JsonKey(includeFromJson: false, includeToJson: false)
@pragma('vm:prefer-inline')
$AgentUpdateCopyWith<AgentUpdate> get copyWith => _$AgentUpdateCopyWithImpl<AgentUpdate>(this as AgentUpdate, _$identity);



@override
bool operator ==(Object other) {
  final _this = this as AgentUpdate;
  return identical(this, other) || (other.runtimeType == runtimeType&&other is AgentUpdate&&(identical(other.name, _this.name) || other.name == _this.name)&&(identical(other.avatarUrl, _this.avatarUrl) || other.avatarUrl == _this.avatarUrl)&&(identical(other.description, _this.description) || other.description == _this.description)&&(identical(other.personaPrompt, _this.personaPrompt) || other.personaPrompt == _this.personaPrompt)&&(identical(other.greeting, _this.greeting) || other.greeting == _this.greeting)&&(identical(other.language, _this.language) || other.language == _this.language)&&(identical(other.voiceId, _this.voiceId) || other.voiceId == _this.voiceId)&&(identical(other.memoryEnabled, _this.memoryEnabled) || other.memoryEnabled == _this.memoryEnabled)&&const DeepCollectionEquality().equals(other.additionalProperties, _this.additionalProperties));
}


@override
int get hashCode {
  final _this = this as AgentUpdate;
  return Object.hash(runtimeType,_this.name,_this.avatarUrl,_this.description,_this.personaPrompt,_this.greeting,_this.language,_this.voiceId,_this.memoryEnabled,const DeepCollectionEquality().hash(_this.additionalProperties));
}

@override
String toString() {
  final _this = this as AgentUpdate;
  return 'AgentUpdate(name: ${_this.name}, avatarUrl: ${_this.avatarUrl}, description: ${_this.description}, personaPrompt: ${_this.personaPrompt}, greeting: ${_this.greeting}, language: ${_this.language}, voiceId: ${_this.voiceId}, memoryEnabled: ${_this.memoryEnabled}, additionalProperties: ${_this.additionalProperties})';
}


}

/// @nodoc
abstract mixin class $AgentUpdateCopyWith<$Res>  {
  factory $AgentUpdateCopyWith(AgentUpdate value, $Res Function(AgentUpdate) _then) = _$AgentUpdateCopyWithImpl;
@useResult
$Res call({
@JsonKey(includeIfNull: false, fromJson: AgentUpdate._read_name, toJson: AgentUpdate._write_name) String? name,@JsonKey(name: "avatar_url", includeIfNull: false) String? avatarUrl,@JsonKey(includeIfNull: false) String? description,@JsonKey(name: "persona_prompt", includeIfNull: false) String? personaPrompt,@JsonKey(includeIfNull: false) String? greeting,@JsonKey(includeIfNull: false) String? language,@JsonKey(name: "voice_id", includeIfNull: false) String? voiceId,@JsonKey(name: "memory_enabled", includeIfNull: false) bool? memoryEnabled,@JsonKey(readValue: AgentUpdate._extras, fromJson: AgentUpdate._readExtras, includeToJson: false) Map<String, Object?> additionalProperties
});




}
/// @nodoc
class _$AgentUpdateCopyWithImpl<$Res>
    implements $AgentUpdateCopyWith<$Res> {
  _$AgentUpdateCopyWithImpl(this._self, this._then);

  final AgentUpdate _self;
  final $Res Function(AgentUpdate) _then;

/// Create a copy of AgentUpdate
/// with the given fields replaced by the non-null parameter values.
@pragma('vm:prefer-inline') @override $Res call({Object? name = freezed,Object? avatarUrl = freezed,Object? description = freezed,Object? personaPrompt = freezed,Object? greeting = freezed,Object? language = freezed,Object? voiceId = freezed,Object? memoryEnabled = freezed,Object? additionalProperties = null,}) {
  return _then(AgentUpdate(
name: freezed == name ? _self.name : name // ignore: cast_nullable_to_non_nullable
as String?,avatarUrl: freezed == avatarUrl ? _self.avatarUrl : avatarUrl // ignore: cast_nullable_to_non_nullable
as String?,description: freezed == description ? _self.description : description // ignore: cast_nullable_to_non_nullable
as String?,personaPrompt: freezed == personaPrompt ? _self.personaPrompt : personaPrompt // ignore: cast_nullable_to_non_nullable
as String?,greeting: freezed == greeting ? _self.greeting : greeting // ignore: cast_nullable_to_non_nullable
as String?,language: freezed == language ? _self.language : language // ignore: cast_nullable_to_non_nullable
as String?,voiceId: freezed == voiceId ? _self.voiceId : voiceId // ignore: cast_nullable_to_non_nullable
as String?,memoryEnabled: freezed == memoryEnabled ? _self.memoryEnabled : memoryEnabled // ignore: cast_nullable_to_non_nullable
as bool?,additionalProperties: null == additionalProperties ? _self.additionalProperties : additionalProperties // ignore: cast_nullable_to_non_nullable
as Map<String, Object?>,
  ));
}

}


/// Adds pattern-matching-related methods to [AgentUpdate].
extension AgentUpdatePatterns on AgentUpdate {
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
