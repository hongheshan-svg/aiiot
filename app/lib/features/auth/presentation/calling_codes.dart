/// A country or region a phone number can be from. Its name is in the strings.
class CallingCode {
  const CallingCode(this.region, this.code);

  /// ISO 3166-1 alpha-2.
  final String region;

  /// With the plus sign.
  final String code;
}

/// The codes to offer: those the brand lists, in its order, or all known ones
/// while it lists none. The first is preselected.
List<CallingCode> offeredCallingCodes(List<String> allowed) => allowed.isEmpty
    ? callingCodes
    : [
        for (final code in allowed)
          callingCodes.where((known) => known.code == code).firstOrNull ??
              CallingCode('', code),
      ];

/// The codes the app has a region name for.
const callingCodes = [
  CallingCode('CN', '+86'),
  CallingCode('HK', '+852'),
  CallingCode('MO', '+853'),
  CallingCode('TW', '+886'),
  CallingCode('US', '+1'),
  CallingCode('GB', '+44'),
  CallingCode('JP', '+81'),
  CallingCode('KR', '+82'),
  CallingCode('SG', '+65'),
  CallingCode('AU', '+61'),
  CallingCode('DE', '+49'),
  CallingCode('FR', '+33'),
];
