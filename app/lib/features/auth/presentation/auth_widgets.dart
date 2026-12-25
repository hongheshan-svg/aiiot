import 'package:flutter/services.dart';

import '../../../core/widgets/inputs.dart';

final _emailPattern = RegExp(r'^[^@\s]+@[^@\s]+\.[^@\s]+$');

bool isEmail(String text) => _emailPattern.hasMatch(text.trim());

/// Turns what people type into E.164. [code] is the chosen calling code; a text
/// starting with "+" brings its own. Spaces, hyphens, parentheses and dots are
/// ignored. Null when it is not a number of that country.
String? normalizePhone(String text, {String code = '+86'}) {
  final compact = toHalfWidth(text).replaceAll(RegExp(r'[\s\-().]'), '');
  final mainland = RegExp(r'^\+861[3-9]\d{9}$');
  final e164 = RegExp(r'^\+[1-9]\d{6,14}$');
  final String number;
  if (compact.startsWith('+')) {
    number = compact;
  } else {
    if (!RegExp(r'^[1-9]\d{3,13}$').hasMatch(compact)) return null;
    number = '$code$compact';
  }
  final pattern = number.startsWith('+86') ? mainland : e164;
  return pattern.hasMatch(number) ? number : null;
}

const emailFormatters = <TextInputFormatter>[HalfWidthFormatter()];
