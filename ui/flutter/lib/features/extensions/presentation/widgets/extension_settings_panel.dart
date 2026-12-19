import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;
import 'package:flutter/material.dart' show Icons;
import 'package:flutter/widgets.dart';

import '../../../../api/model/extension.dart' as api_extension;
import '../../../../core/utils/breakpoints.dart';
import '../../../../l10n/l10n.dart';
import '../../../../shared/theme/app_palette.dart';
import '../../../../shared/widgets/app_primary_button.dart';
import 'extension_setting_field.dart';

class ExtensionSettingsPanel extends StatefulWidget {
  const ExtensionSettingsPanel({super.key, required this.extension, required this.onClose, required this.onSave});

  final api_extension.Extension extension;
  final VoidCallback onClose;
  final ValueChanged<Map<String, dynamic>> onSave;

  @override
  State<ExtensionSettingsPanel> createState() => _ExtensionSettingsPanelState();
}

class _ExtensionSettingsPanelState extends State<ExtensionSettingsPanel> {
  final _controllers = <String, TextEditingController>{};
  final _selections = <String, List<Object>>{};

  List<api_extension.Setting> get settings => widget.extension.settings ?? const [];

  @override
  void initState() {
    super.initState();
    for (final setting in settings) {
      final value = setting.value;
      if (setting.multiple) {
        _selections[setting.name] = value is List ? List<Object>.from(value) : [];
      } else {
        _controllers[setting.name] = TextEditingController(text: value?.toString() ?? '');
      }
    }
  }

  @override
  void dispose() {
    for (final controller in _controllers.values) {
      controller.dispose();
    }
    super.dispose();
  }

  void _save() {
    final values = <String, dynamic>{..._selections};
    for (final setting in settings) {
      if (setting.multiple) continue;
      final text = _controllers[setting.name]!.text.trim();
      values[setting.name] = switch (setting.type) {
        api_extension.SettingType.number => num.tryParse(text) ?? 0,
        api_extension.SettingType.boolean => text == 'true' || text == '1' || text.toLowerCase() == 'yes',
        api_extension.SettingType.string => text,
      };
    }
    widget.onSave(values);
  }

  @override
  Widget build(BuildContext context) {
    final palette = AppPalette.of(context);
    final valid = !settings.any((field) => field.multiple && field.required && _selections[field.name]!.isEmpty);
    return Positioned.fill(
      child: Row(
        children: [
          Expanded(
            child: GestureDetector(
              onTap: widget.onClose,
              child: ColoredBox(color: const Color(0x66000000), child: const SizedBox.expand()),
            ),
          ),
          Container(
            width: MediaQuery.sizeOf(context).width < Breakpoints.mobile ? MediaQuery.sizeOf(context).width : 420,
            decoration: BoxDecoration(
              color: palette.bg,
              border: Border(left: BorderSide(color: palette.border)),
            ),
            child: SafeArea(
              child: Column(
                children: [
                  SizedBox(
                    height: 56,
                    child: Padding(
                      padding: const EdgeInsets.symmetric(horizontal: 18),
                      child: Row(
                        children: [
                          Expanded(
                            child: Text(
                              widget.extension.title,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(color: palette.textPrimary, fontSize: 16, fontWeight: FontWeight.w800),
                            ),
                          ),
                          shad.GhostButton(
                            density: shad.ButtonDensity.icon,
                            onPressed: widget.onClose,
                            child: const Icon(Icons.close),
                          ),
                        ],
                      ),
                    ),
                  ),
                  Expanded(
                    child: ListView.separated(
                      padding: const EdgeInsets.all(18),
                      itemCount: settings.length,
                      separatorBuilder: (_, _) => const SizedBox(height: 14),
                      itemBuilder: (context, index) {
                        final setting = settings[index];
                        if (setting.multiple) {
                          return ExtensionSettingField.multiple(
                            setting: setting,
                            selected: _selections[setting.name]!,
                            onChanged: (next) => setState(() => _selections[setting.name] = next),
                          );
                        }
                        return ExtensionSettingField(setting: setting, controller: _controllers[setting.name]!);
                      },
                    ),
                  ),
                  Container(
                    padding: const EdgeInsets.all(18),
                    decoration: BoxDecoration(
                      border: Border(top: BorderSide(color: palette.border)),
                    ),
                    child: Row(
                      mainAxisAlignment: MainAxisAlignment.end,
                      children: [
                        shad.SecondaryButton(onPressed: widget.onClose, child: Text(context.l10n.cancel)),
                        const SizedBox(width: 10),
                        AppPrimaryButton(onPressed: valid ? _save : null, child: Text(context.l10n.save)),
                      ],
                    ),
                  ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}
