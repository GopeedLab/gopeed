import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';

import 'login_native_form_config.dart';
import 'login_native_form_stub.dart'
    if (dart.library.js_interop) 'login_native_form_web.dart' as platform;

/// The credential form of the Web login page, hosted as a real `<form>`.
///
/// Hosting the fields in a regular HTML form lets browser password managers
/// recognize and fill them. Generated form values are passed to [onSubmit].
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
