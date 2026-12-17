import 'package:flutter/widgets.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' hide Column, Expanded, Flexible, Row;

import '../../../../api/model/extension.dart';
import '../../../../l10n/l10n.dart';
import '../../../../shared/theme/app_design_tokens.dart';
import '../../../../shared/theme/app_palette.dart';
import '../../../../shared/widgets/app_text_field.dart';
import '../../../../shared/widgets/setting_multi_select.dart';
import '../../application/download_options.dart';

class DownloadChoiceSelect extends StatelessWidget {
  const DownloadChoiceSelect({
    super.key,
    required this.state,
    required this.placeholder,
    required this.batch,
    required this.onChange,
    this.resetLabel,
    this.matching,
  });

  final DownloadField state;
  final String placeholder;
  final bool batch;
  final String? resetLabel;
  final List<DownloadField> Function()? matching;
  final ValueChanged<Object?> onChange;

  @override
  Widget build(BuildContext context) {
    late final files = matching?.call();
    String optionLabel(Option item) {
      final matchingFiles = files;
      if (matchingFiles == null || matchingFiles.isEmpty) return item.label;
      final value = state.setting.multiple ? [item.value] : item.value;
      final count = matchingFiles.where((file) => file.supports(value)).length;
      return '${item.label} ($count/${matchingFiles.length})';
    }

    if (state.setting.multiple) {
      final value = state.value;
      return SettingMultiSelect(
        options: state.choices,
        value: value is List ? value.cast<Object>() : const [],
        placeholder: placeholder,
        labelBuilder: optionLabel,
        resetLabel: resetLabel,
        onReset: resetLabel == null ? null : () => onChange(null),
        onChanged: (next) => onChange(batch && next.isEmpty ? null : next),
      );
    }
    final selected = state.choices.indexWhere((item) => item.value == state.value);
    Widget label(String text) =>
        Text(text, maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 12));
    return LayoutBuilder(
      builder: (context, bounds) => Select<int>(
        value: selected < 0 ? null : selected,
        placeholder: label(placeholder),
        constraints: BoxConstraints.tightFor(width: bounds.maxWidth),
        padding: const EdgeInsets.symmetric(horizontal: AppDesignTokens.space8, vertical: AppDesignTokens.space4),
        popupConstraints: BoxConstraints(maxHeight: 256, maxWidth: bounds.maxWidth.clamp(184.0, double.infinity)),
        popupWidthConstraint: PopoverConstraint.anchorMinSize,
        itemBuilder: (context, index) => label(state.choices[index].label),
        popup: (context) {
          return SelectPopup<int>(
            items: SelectItemList(
              children: [
                if (resetLabel != null) SelectItemButton<int>(value: -1, child: Text(resetLabel!)),
                for (final (index, option) in state.choices.indexed)
                  SelectItemButton<int>(value: index, child: Text(optionLabel(option))),
              ],
            ),
          );
        },
        onChanged: (index) {
          if (index != null) onChange(index < 0 ? null : state.choices[index].value);
        },
      ),
    );
  }
}

class DownloadOptionEditor extends StatelessWidget {
  const DownloadOptionEditor({
    super.key,
    required this.state,
    required this.batch,
    required this.edited,
    required this.onReset,
    required this.onChange,
  });

  final DownloadField state;
  final bool batch;
  final bool edited;
  final VoidCallback onReset;
  final ValueChanged<Object?> onChange;

  @override
  Widget build(BuildContext context) {
    final field = state.setting;
    final palette = AppPalette.of(context);
    return Padding(
      padding: const EdgeInsets.only(bottom: AppDesignTokens.space12),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SizedBox(
            width: double.infinity,
            child: Wrap(
              spacing: AppDesignTokens.space8,
              runSpacing: AppDesignTokens.space4,
              alignment: WrapAlignment.spaceBetween,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [
                Text(field.title, style: const TextStyle(fontWeight: FontWeight.w600)),
                ConstrainedBox(
                  constraints: BoxConstraints(maxWidth: field.type == SettingType.number ? 132 : 164),
                  child: _input(context),
                ),
              ],
            ),
          ),
          if (field.description.isNotEmpty) Text(field.description, style: TextStyle(color: palette.textSecondary)),
          if (batch ? state.value != null : edited)
            Align(
              alignment: AlignmentDirectional.centerEnd,
              child: GhostButton(
                density: ButtonDensity.compact,
                onPressed: onReset,
                child: Text(batch ? context.l10n.fileDefaults : context.l10n.followSettings),
              ),
            ),
          if (!state.valid && !(batch && state.value == null))
            Text(
              state.value == null || state.value == '' || (state.value is List && (state.value as List).isEmpty)
                  ? context.l10n.required
                  : context.l10n.invalidOption,
              style: TextStyle(color: palette.error),
            )
          else if (state.unavailable)
            Text(context.l10n.batchOptionUnavailable, style: TextStyle(color: palette.textSecondary)),
        ],
      ),
    );
  }

  Widget _input(BuildContext context) {
    final field = state.setting;
    final value = state.value;
    if (field.type == SettingType.boolean) return Switch(value: value == true, onChanged: onChange);
    if (field.options?.isNotEmpty == true) {
      return DownloadChoiceSelect(state: state, batch: batch, placeholder: context.l10n.select, onChange: onChange);
    }
    return DownloadOptionText(state: state, onChange: onChange);
  }
}

// A batch edit may change this value while the row stays mounted.
class DownloadOptionText extends StatefulWidget {
  const DownloadOptionText({super.key, required this.state, required this.onChange});
  final DownloadField state;
  final ValueChanged<Object?> onChange;

  @override
  State<DownloadOptionText> createState() => _DownloadOptionTextState();
}

class _DownloadOptionTextState extends State<DownloadOptionText> {
  late final controller = TextEditingController(text: widget.state.value?.toString());

  Object _parse(String text) => widget.state.setting.type == SettingType.number ? num.tryParse(text) ?? text : text;

  @override
  void didUpdateWidget(DownloadOptionText oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (_parse(controller.text) != widget.state.value) {
      controller.text = widget.state.value?.toString() ?? '';
    }
  }

  @override
  void dispose() {
    controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => AppTextField(
    controller: controller,
    padding: const EdgeInsets.symmetric(horizontal: AppDesignTokens.space8, vertical: AppDesignTokens.space4),
    keyboardType: widget.state.setting.type == SettingType.number
        ? const TextInputType.numberWithOptions(decimal: true, signed: true)
        : TextInputType.text,
    onChanged: (text) => widget.onChange(_parse(text)),
  );
}
