import 'package:flutter/widgets.dart';

import '../../../../api/model/extension.dart';

/// Builds the settings payload submitted for [extension].
///
/// Password fields submit their raw input; an empty password field sends the
/// server mask sentinel so the stored secret is kept.
Map<String, dynamic> buildExtensionSettingValues(Extension extension, Map<String, TextEditingController> controllers) {
  final values = <String, dynamic>{};
  for (final setting in extension.settings ?? const <Setting>[]) {
    if (setting.multiple) continue;
    final raw = controllers[setting.name]?.text ?? '';
    final text = raw.trim();
    values[setting.name] = switch (setting.type) {
      SettingType.number => num.tryParse(text) ?? 0,
      SettingType.boolean => text == 'true' || text == '1' || text.toLowerCase() == 'yes',
      SettingType.string => text,
      SettingType.password => raw.trim().isEmpty ? extensionPasswordMask : raw,
    };
  }
  return values;
}
