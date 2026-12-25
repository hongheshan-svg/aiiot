// Dates, times and numbers in the active language. Never build them by hand.

import 'package:flutter/widgets.dart';
import 'package:intl/intl.dart';

/// Formats for the language of the surrounding app. Times are shown in the
/// device's time zone.
class AppFormats {
  AppFormats(this.localeName);

  factory AppFormats.of(BuildContext context) =>
      AppFormats(Localizations.localeOf(context).toString());

  final String localeName;

  /// Month, day and weekday.
  String day(DateTime time) =>
      DateFormat.MMMMEEEEd(localeName).format(time.toLocal());

  /// Year, month and day.
  String date(DateTime time) =>
      DateFormat.yMMMd(localeName).format(time.toLocal());

  /// Month, day and 24-hour time; with the year when it is not the current one.
  String dateTime(DateTime time, {DateTime? now}) {
    final local = time.toLocal();
    final format = local.year == (now ?? DateTime.now()).year
        ? DateFormat.MMMd(localeName)
        : DateFormat.yMMMd(localeName);
    return format.add_Hm().format(local);
  }

  String number(num value) =>
      NumberFormat.decimalPattern(localeName).format(value);
}
