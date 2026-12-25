import '../../../core/api/api.dart';

/// The calling code left out when a number is shown, the one sign-in offers.
const _homeCode = '+86';

/// The phone number or email the user signs in with, as they would type it.
String accountName(User user) {
  final phone = user.phone;
  if (phone == null || phone.isEmpty) return user.email ?? '';
  return phone.startsWith(_homeCode)
      ? phone.substring(_homeCode.length)
      : phone;
}

/// [accountName] with the middle of a phone number hidden: 138****0000.
String maskedAccount(User user) {
  final name = accountName(user);
  if ((user.phone ?? '').isEmpty || name.length < 8) return name;
  return '${name.substring(0, 3)}****${name.substring(name.length - 4)}';
}

/// Whether [input] names the account of [user].
bool isAccountName(User user, String input) {
  final phone = user.phone ?? '';
  if (phone.isNotEmpty) {
    final typed = input.replaceAll(RegExp(r'[\s\-().]'), '');
    if (typed == phone || typed == accountName(user)) return true;
  }
  final email = user.email ?? '';
  return email.isNotEmpty && input.trim().toLowerCase() == email.toLowerCase();
}
