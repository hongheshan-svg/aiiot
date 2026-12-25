// Colour arithmetic behind the white-label rules of the design specification,
// section 6.

import 'package:flutter/painting.dart';

const defaultPrimary = Color(0xFF2563EB);
const defaultSecondary = Color(0xFF6D4AE0);

const white = Color(0xFFFFFFFF);
const black = Color(0xFF000000);

/// [color] with [amount] (0 to 1) of [other] mixed in.
Color mix(Color color, Color other, double amount) =>
    Color.lerp(color, other, amount)!;

double contrast(Color a, Color b) {
  final [low, high] = [a.computeLuminance(), b.computeLuminance()]..sort();
  return (high + 0.05) / (low + 0.05);
}

/// Text on a [fill] button: white, else [ink], else black. The last step covers
/// the narrow band of mid tones where neither of the first two is readable.
Color textOn(Color fill, Color ink) {
  if (contrast(fill, white) >= 4.5) return white;
  if (contrast(fill, ink) >= 4.5) return ink;
  return black;
}

/// [color] moved towards [towards] until it reads on [background].
Color readable(Color color, Color background, {Color towards = black}) {
  var result = color;
  for (var step = 1; step <= 20 && contrast(result, background) < 4.5; step++) {
    result = mix(color, towards, step / 20);
  }
  return result;
}
