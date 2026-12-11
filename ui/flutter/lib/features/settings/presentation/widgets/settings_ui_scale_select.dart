import 'package:flutter/widgets.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

import '../../../../shared/widgets/app_ui_scale.dart';

class SettingsUiScaleSelect extends StatelessWidget {
  const SettingsUiScaleSelect({super.key, required this.value, required this.onChanged});

  final int value;
  final ValueChanged<int> onChanged;

  @override
  Widget build(BuildContext context) {
    return LayoutBuilder(
      builder: (context, constraints) {
        final width = constraints.maxWidth < 220 ? constraints.maxWidth : 220.0;
        return shad.Select<int>(
          key: const ValueKey('settings-ui-scale-select'),
          value: AppUiScaleLevels.normalize(value),
          constraints: BoxConstraints.tightFor(width: width, height: 36),
          itemBuilder: (context, selected) => Text('$selected%', maxLines: 1, overflow: TextOverflow.ellipsis),
          popup: (context) => shad.SelectPopup<int>(
            items: shad.SelectItemList(
              children: [
                for (final percent in AppUiScaleLevels.values)
                  shad.SelectItemButton<int>(value: percent, child: Text('$percent%')),
              ],
            ),
          ),
          onChanged: (selected) {
            if (selected != null) {
              onChanged(selected);
            }
          },
        );
      },
    );
  }
}
