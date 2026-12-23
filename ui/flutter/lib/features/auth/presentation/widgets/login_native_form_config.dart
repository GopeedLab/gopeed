import 'dart:ui';

/// Called with the credentials typed into the native form.
typedef LoginNativeFormSubmit = void Function(String username, String password);

/// Styling and copy for the DOM login form used on Web.
///
/// The card, the title and the loading state stay in Flutter; only the
/// credential fields and the submit button live in the DOM so browser password
/// managers can autofill and save them.
class LoginNativeFormConfig {
  const LoginNativeFormConfig({
    required this.usernameLabel,
    required this.passwordLabel,
    required this.submitLabel,
    required this.errorText,
    required this.enabled,
    required this.height,
    required this.labelColor,
    required this.textColor,
    required this.errorColor,
    required this.borderColor,
    required this.inputBackground,
    required this.buttonBackground,
    required this.buttonForeground,
    required this.focusColor,
    required this.radius,
  });

  final String usernameLabel;
  final String passwordLabel;
  final String submitLabel;
  final String errorText;
  final bool enabled;
  final double height;
  final Color labelColor;
  final Color textColor;
  final Color errorColor;
  final Color borderColor;
  final Color inputBackground;
  final Color buttonBackground;
  final Color buttonForeground;
  final Color focusColor;
  final double radius;
}
