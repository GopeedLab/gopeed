import 'package:flutter/widgets.dart';

import 'login_native_form_config.dart';

/// The native form only exists on Web, so the other platforms never call this.
Widget buildLoginNativeForm({
  required LoginNativeFormConfig config,
  required LoginNativeFormSubmit onSubmit,
  required VoidCallback onChanged,
}) {
  return const SizedBox.shrink();
}

/// The browser password manager only exists on Web.
void storeLoginCredentials({required String username, required String password}) {}
