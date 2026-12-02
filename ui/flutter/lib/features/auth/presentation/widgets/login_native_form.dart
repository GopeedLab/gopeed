import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';

import 'login_native_form_config.dart';
import 'login_native_form_stub.dart'
    if (dart.library.js_interop) 'login_native_form_web.dart' as platform;

/// The credential form of the Web login page, hosted as a real `<form>`.
///
/// Flutter Web paints into a canvas, so the Flutter text fields never appear in
/// the DOM and browser password managers cannot see, fill or save them. On Web
/// this widget hosts a native form inside the same card and reports the values
/// through [onSubmit]; every other platform keeps the Flutter fields.
class NativeLoginForm extends StatelessWidget {
  const NativeLoginForm({
    super.key,
    required this.config,
    required this.onSubmit,
    required this.onChanged,
  });

  final LoginNativeFormConfig config;
  final LoginNativeFormSubmit onSubmit;

  /// Called when the user edits a field, so validation errors can be cleared.
  final VoidCallback onChanged;

  /// Whether the native form is available on the current platform.
  static bool get isSupported => kIsWeb;

  @override
  Widget build(BuildContext context) {
    if (!kIsWeb) return const SizedBox.shrink();
    return platform.buildLoginNativeForm(config: config, onSubmit: onSubmit, onChanged: onChanged);
  }
}

/// Offers the credentials to the browser password manager once the sign-in
/// succeeded, so the next visit can autofill them. No-op off Web.
void storeWebLoginCredentials({required String username, required String password}) {
  if (!kIsWeb) return;
  platform.storeLoginCredentials(username: username, password: password);
}
