/// A country or region a phone number can be from. Its name is in the strings.
class CallingCode {
  const CallingCode(this.region, this.code);

  /// ISO 3166-1 alpha-2.
  final String region;

  /// With the plus sign.
  final String code;
}

/// The codes offered until the brand configuration lists the allowed ones. The
/// first is preselected.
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
