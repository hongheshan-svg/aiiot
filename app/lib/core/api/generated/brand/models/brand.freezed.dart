// GENERATED CODE - DO NOT MODIFY BY HAND
// coverage:ignore-file
// ignore_for_file: type=lint, type=warning, deprecated_member_use, deprecated_member_use_from_same_package
// ignore_for_file: unused_element, deprecated_member_use, deprecated_member_use_from_same_package, use_function_type_syntax_for_parameters, unnecessary_const, avoid_init_to_null, invalid_override_different_default_values_named, prefer_expression_function_bodies, annotate_overrides, invalid_annotation_target, unnecessary_question_mark

part of 'brand.dart';

// **************************************************************************
// FreezedGenerator
// **************************************************************************

// GENERATED CODE - DO NOT MODIFY BY HAND
// dart format off
T _$identity<T>(T value) => value;
/// @nodoc
mixin _$Brand {


/// Create a copy of Brand
/// with the given fields replaced by the non-null parameter values.
@JsonKey(includeFromJson: false, includeToJson: false)
@pragma('vm:prefer-inline')
$BrandCopyWith<Brand> get copyWith => _$BrandCopyWithImpl<Brand>(this as Brand, _$identity);



@override
bool operator ==(Object other) {
  final _this = this as Brand;
  return identical(this, other) || (other.runtimeType == runtimeType&&other is Brand&&(identical(other.name, _this.name) || other.name == _this.name)&&(identical(other.logoUrl, _this.logoUrl) || other.logoUrl == _this.logoUrl)&&(identical(other.primaryColor, _this.primaryColor) || other.primaryColor == _this.primaryColor)&&(identical(other.secondaryColor, _this.secondaryColor) || other.secondaryColor == _this.secondaryColor)&&(identical(other.darkMode, _this.darkMode) || other.darkMode == _this.darkMode)&&(identical(other.supportUrl, _this.supportUrl) || other.supportUrl == _this.supportUrl)&&(identical(other.privacyUrl, _this.privacyUrl) || other.privacyUrl == _this.privacyUrl)&&(identical(other.termsUrl, _this.termsUrl) || other.termsUrl == _this.termsUrl)&&const DeepCollectionEquality().equals(other.features, _this.features)&&(identical(other.defaultLocale, _this.defaultLocale) || other.defaultLocale == _this.defaultLocale)&&const DeepCollectionEquality().equals(other.supportedLocales, _this.supportedLocales)&&const DeepCollectionEquality().equals(other.phoneCallingCodes, _this.phoneCallingCodes)&&const DeepCollectionEquality().equals(other.regions, _this.regions)&&(identical(other.termsVersion, _this.termsVersion) || other.termsVersion == _this.termsVersion)&&(identical(other.voiceCloneLimit, _this.voiceCloneLimit) || other.voiceCloneLimit == _this.voiceCloneLimit)&&const DeepCollectionEquality().equals(other.additionalProperties, _this.additionalProperties));
}


@override
int get hashCode {
  final _this = this as Brand;
  return Object.hash(runtimeType,_this.name,_this.logoUrl,_this.primaryColor,_this.secondaryColor,_this.darkMode,_this.supportUrl,_this.privacyUrl,_this.termsUrl,const DeepCollectionEquality().hash(_this.features),_this.defaultLocale,const DeepCollectionEquality().hash(_this.supportedLocales),const DeepCollectionEquality().hash(_this.phoneCallingCodes),const DeepCollectionEquality().hash(_this.regions),_this.termsVersion,_this.voiceCloneLimit,const DeepCollectionEquality().hash(_this.additionalProperties));
}

@override
String toString() {
  final _this = this as Brand;
  return 'Brand(name: ${_this.name}, logoUrl: ${_this.logoUrl}, primaryColor: ${_this.primaryColor}, secondaryColor: ${_this.secondaryColor}, darkMode: ${_this.darkMode}, supportUrl: ${_this.supportUrl}, privacyUrl: ${_this.privacyUrl}, termsUrl: ${_this.termsUrl}, features: ${_this.features}, defaultLocale: ${_this.defaultLocale}, supportedLocales: ${_this.supportedLocales}, phoneCallingCodes: ${_this.phoneCallingCodes}, regions: ${_this.regions}, termsVersion: ${_this.termsVersion}, voiceCloneLimit: ${_this.voiceCloneLimit}, additionalProperties: ${_this.additionalProperties})';
}


}

/// @nodoc
abstract mixin class $BrandCopyWith<$Res>  {
  factory $BrandCopyWith(Brand value, $Res Function(Brand) _then) = _$BrandCopyWithImpl;
@useResult
$Res call({
@JsonKey(required: true, disallowNullValue: true) String name,@JsonKey(name: "logo_url", includeIfNull: false) String? logoUrl,@JsonKey(name: "primary_color", required: true, disallowNullValue: true, fromJson: Brand._read_primaryColor, toJson: Brand._write_primaryColor) String primaryColor,@JsonKey(name: "secondary_color", includeIfNull: false, fromJson: Brand._read_secondaryColor, toJson: Brand._write_secondaryColor) String? secondaryColor,@JsonKey(name: "dark_mode", required: true, disallowNullValue: true, fromJson: Brand._read_darkMode, toJson: Brand._write_darkMode) DarkMode darkMode,@JsonKey(name: "support_url", includeIfNull: false) String? supportUrl,@JsonKey(name: "privacy_url", includeIfNull: false) String? privacyUrl,@JsonKey(name: "terms_url", includeIfNull: false) String? termsUrl,@JsonKey(required: true, disallowNullValue: true) List<String> features,@JsonKey(name: "default_locale", required: true, disallowNullValue: true) String defaultLocale,@JsonKey(name: "supported_locales", required: true, disallowNullValue: true) List<String> supportedLocales,@JsonKey(name: "phone_calling_codes", required: true, disallowNullValue: true) List<String> phoneCallingCodes,@JsonKey(required: true, disallowNullValue: true) List<Region> regions,@JsonKey(name: "terms_version", required: true, disallowNullValue: true) String termsVersion,@JsonKey(name: "voice_clone_limit", required: true, disallowNullValue: true, fromJson: Brand._read_voiceCloneLimit, toJson: Brand._write_voiceCloneLimit) int voiceCloneLimit,@JsonKey(readValue: Brand._extras, fromJson: Brand._readExtras, includeToJson: false) Map<String, Object?> additionalProperties
});




}
/// @nodoc
class _$BrandCopyWithImpl<$Res>
    implements $BrandCopyWith<$Res> {
  _$BrandCopyWithImpl(this._self, this._then);

  final Brand _self;
  final $Res Function(Brand) _then;

/// Create a copy of Brand
/// with the given fields replaced by the non-null parameter values.
@pragma('vm:prefer-inline') @override $Res call({Object? name = null,Object? logoUrl = freezed,Object? primaryColor = null,Object? secondaryColor = freezed,Object? darkMode = null,Object? supportUrl = freezed,Object? privacyUrl = freezed,Object? termsUrl = freezed,Object? features = null,Object? defaultLocale = null,Object? supportedLocales = null,Object? phoneCallingCodes = null,Object? regions = null,Object? termsVersion = null,Object? voiceCloneLimit = null,Object? additionalProperties = null,}) {
  return _then(Brand(
name: null == name ? _self.name : name // ignore: cast_nullable_to_non_nullable
as String,logoUrl: freezed == logoUrl ? _self.logoUrl : logoUrl // ignore: cast_nullable_to_non_nullable
as String?,primaryColor: null == primaryColor ? _self.primaryColor : primaryColor // ignore: cast_nullable_to_non_nullable
as String,secondaryColor: freezed == secondaryColor ? _self.secondaryColor : secondaryColor // ignore: cast_nullable_to_non_nullable
as String?,darkMode: null == darkMode ? _self.darkMode : darkMode // ignore: cast_nullable_to_non_nullable
as DarkMode,supportUrl: freezed == supportUrl ? _self.supportUrl : supportUrl // ignore: cast_nullable_to_non_nullable
as String?,privacyUrl: freezed == privacyUrl ? _self.privacyUrl : privacyUrl // ignore: cast_nullable_to_non_nullable
as String?,termsUrl: freezed == termsUrl ? _self.termsUrl : termsUrl // ignore: cast_nullable_to_non_nullable
as String?,features: null == features ? _self.features : features // ignore: cast_nullable_to_non_nullable
as List<String>,defaultLocale: null == defaultLocale ? _self.defaultLocale : defaultLocale // ignore: cast_nullable_to_non_nullable
as String,supportedLocales: null == supportedLocales ? _self.supportedLocales : supportedLocales // ignore: cast_nullable_to_non_nullable
as List<String>,phoneCallingCodes: null == phoneCallingCodes ? _self.phoneCallingCodes : phoneCallingCodes // ignore: cast_nullable_to_non_nullable
as List<String>,regions: null == regions ? _self.regions : regions // ignore: cast_nullable_to_non_nullable
as List<Region>,termsVersion: null == termsVersion ? _self.termsVersion : termsVersion // ignore: cast_nullable_to_non_nullable
as String,voiceCloneLimit: null == voiceCloneLimit ? _self.voiceCloneLimit : voiceCloneLimit // ignore: cast_nullable_to_non_nullable
as int,additionalProperties: null == additionalProperties ? _self.additionalProperties : additionalProperties // ignore: cast_nullable_to_non_nullable
as Map<String, Object?>,
  ));
}

}


/// Adds pattern-matching-related methods to [Brand].
extension BrandPatterns on Brand {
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
