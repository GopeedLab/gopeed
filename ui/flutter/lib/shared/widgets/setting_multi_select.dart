import 'package:shadcn_flutter/shadcn_flutter.dart';

import '../../api/model/extension.dart';
import '../theme/app_design_tokens.dart';

/// A single-line summary keeps the row height stable even with many selections.
class SettingMultiSelect extends StatelessWidget {
  const SettingMultiSelect({
    super.key,
    required this.options,
    required this.value,
    required this.placeholder,
    required this.onChanged,
    this.labelBuilder,
    this.resetLabel,
    this.onReset,
  });

  final List<Option> options;
  final List<Object> value;
  final String placeholder;
  final ValueChanged<List<Object>> onChanged;
  final String Function(Option)? labelBuilder;
  final String? resetLabel;
  final VoidCallback? onReset;

  @override
  Widget build(BuildContext context) {
    Widget label(String text) =>
        Text(text, maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 13));
    return LayoutBuilder(
      builder: (context, bounds) => Select<List<Object>>(
        value: value.isEmpty ? null : value,
        placeholder: label(placeholder),
        constraints: BoxConstraints.tightFor(width: bounds.maxWidth),
        padding: const EdgeInsets.symmetric(horizontal: AppDesignTokens.space8, vertical: AppDesignTokens.space4),
        popupConstraints: BoxConstraints(maxHeight: 256, maxWidth: bounds.maxWidth.clamp(184.0, double.infinity)),
        popupWidthConstraint: PopoverConstraint.anchorMinSize,
        canUnselect: true,
        autoClosePopover: false,
        itemBuilder: (context, selected) =>
            label(options.where((item) => selected.contains(item.value)).map((item) => item.label).join(', ')),
        valueSelectionPredicate: (selected, item) => selected?.contains(item) ?? false,
        valueSelectionHandler: (selected, item, checked) {
          // A reset restores inheritance, while [] explicitly clears an optional selection.
          if (item == null) return null;
          final next = {...?selected};
          checked ? next.add(item) : next.remove(item);
          return next.toList();
        },
        popup: (context) => SelectPopup<Object>(
          items: SelectItemList(
            children: [
              for (final option in options)
                SelectItemButton<Object>(value: option.value, child: Text(labelBuilder?.call(option) ?? option.label)),
              if (onReset != null && resetLabel != null)
                SelectItemButton<Object?>(value: null, child: Text(resetLabel!)),
            ],
          ),
        ),
        onChanged: (next) => next == null ? onReset?.call() : onChanged(next),
      ),
    );
  }
}
