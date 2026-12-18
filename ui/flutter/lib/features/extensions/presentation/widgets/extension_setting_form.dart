import 'package:flutter/widgets.dart';

import '../../../../api/model/extension.dart';

/// Builds the settings payload submitted for [extension].
///
/// Password fields submit their raw input so an untouched server mask is
/// echoed back unchanged and the server preserves the stored secret.
Map<String, dynamic> buildExtensionSettingValues(Extension extension, Map<String, TextEditingController> controllers) {
  final values = <String, dynamic>{};
  for (final setting in extension.settings ?? const <Setting>[]) {
    final raw = controllers[setting.name]?.text ?? '';
    final text = raw.trim();
    values[setting.name] = switch (setting.type) {
      SettingType.number => num.tryParse(text) ?? 0,
      SettingType.boolean => text == 'true' || text == '1' || text.toLowerCase() == 'yes',
      SettingType.string => text,
      SettingType.password => raw,
    };
  }
  return values;
}
