import 'package:shadcn_flutter/shadcn_flutter.dart';
import 'package:flutter/services.dart';

import '../../../../api/model/extension.dart';
import '../../../../l10n/l10n.dart';
import '../../../../shared/theme/app_palette.dart';
import '../../../../shared/widgets/app_text_field.dart';
import '../../../../shared/widgets/setting_multi_select.dart';

class ExtensionSettingField extends StatelessWidget {
  const ExtensionSettingField({super.key, required this.setting, required TextEditingController controller})
    : _controller = controller,
      selected = const [],
      onChanged = null;

  const ExtensionSettingField.multiple({
    super.key,
    required this.setting,
    required this.selected,
    required ValueChanged<List<Object>> this.onChanged,
  }) : _controller = null;

  final Setting setting;
  final TextEditingController? _controller;
  final List<Object> selected;
  final ValueChanged<List<Object>>? onChanged;

  @override
  Widget build(BuildContext context) {
    final palette = AppPalette.of(context);
    final compact = setting.type == SettingType.boolean || setting.options?.isNotEmpty == true;
    final title = Text(
      setting.title,
      style: TextStyle(color: palette.textPrimary, fontSize: 13, fontWeight: FontWeight.w700),
    );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (compact)
          SizedBox(
            width: double.infinity,
            child: Wrap(
              spacing: 8,
              runSpacing: 4,
              alignment: WrapAlignment.spaceBetween,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [
                title,
                ConstrainedBox(constraints: const BoxConstraints(maxWidth: 168), child: _buildInput(context)),
              ],
            ),
          )
        else
          title,
        if (setting.description.isNotEmpty) ...[
          const SizedBox(height: 4),
          Text(setting.description, style: TextStyle(color: palette.textSecondary, fontSize: 12, height: 1.35)),
        ],
        if (!compact) const SizedBox(height: 8),
        if (!compact) _buildInput(context),
        if (setting.multiple && setting.required && selected.isEmpty)
          Text(context.l10n.required, style: TextStyle(color: palette.error)),
      ],
    );
  }

  Widget _buildInput(BuildContext context) {
    if (setting.multiple) {
      return SettingMultiSelect(
        options: setting.options ?? const [],
        value: selected,
        placeholder: context.l10n.select,
        onChanged: onChanged!,
      );
    }
    final controller = _controller!;
    if (setting.type == SettingType.boolean) {
      return ValueListenableBuilder<TextEditingValue>(
        valueListenable: controller,
        builder: (context, value, _) =>
            Switch(value: value.text == 'true', onChanged: (enabled) => controller.text = enabled.toString()),
      );
    }

    if (setting.type == SettingType.password) {
      return AppTextField(
        controller: controller,
        obscureText: true,
        autocorrect: false,
        enableSuggestions: false,
        placeholder: Text(context.l10n.extensionPasswordLeaveBlank),
      );
    }

    final options = setting.options;
    if (options != null && options.isNotEmpty) {
      return ValueListenableBuilder<TextEditingValue>(
        valueListenable: controller,
        builder: (context, value, _) => LayoutBuilder(
          builder: (context, constraints) => Select<String>(
            value: options.any((option) => option.value.toString() == value.text) ? value.text : null,
            placeholder: Text(setting.title),
            constraints: BoxConstraints.tightFor(width: constraints.maxWidth),
            popupConstraints: const BoxConstraints(maxHeight: 240),
            itemBuilder: (context, selectedValue) => Text(
              options.firstWhere((option) => option.value.toString() == selectedValue).label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
            ),
            popup: (context) => SelectPopup<String>(
              items: SelectItemList(
                children: [
                  for (final option in options)
                    SelectItemButton<String>(value: option.value.toString(), child: Text(option.label)),
                ],
              ),
            ),
            onChanged: (selectedValue) {
              if (selectedValue != null) controller.text = selectedValue;
            },
          ),
        ),
      );
    }

    final isNumber = setting.type == SettingType.number;
    return AppTextField(
      controller: controller,
      keyboardType: isNumber ? const TextInputType.numberWithOptions(decimal: true, signed: true) : TextInputType.text,
      inputFormatters: isNumber
          ? [
              TextInputFormatter.withFunction(
                (oldValue, newValue) => RegExp(r'^-?\d*\.?\d*$').hasMatch(newValue.text) ? newValue : oldValue,
              ),
            ]
          : null,
    );
  }
}
