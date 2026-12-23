import 'package:flutter/widgets.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

import '../../../../api/model/downloader_config.dart';
import '../../../../l10n/l10n.dart';
import '../../../../util/util.dart';

class SettingsStartupWindowSelect extends StatelessWidget {
  const SettingsStartupWindowSelect({super.key, required this.value, required this.onChanged});

  final StartupWindowMode value;
  final ValueChanged<StartupWindowMode> onChanged;

  @override
  Widget build(BuildContext context) {
    return LayoutBuilder(
      builder: (context, constraints) {
        final width = constraints.maxWidth < 220 ? constraints.maxWidth : 220.0;
        return shad.Select<StartupWindowMode>(
          key: const ValueKey('settings-startup-window-select'),
          value: value,
          constraints: BoxConstraints.tightFor(width: width, height: 36),
          itemBuilder: (context, selected) =>
              Text(_labelFor(context, selected), maxLines: 1, overflow: TextOverflow.ellipsis),
          popup: (context) => shad.SelectPopup<StartupWindowMode>(
            items: shad.SelectItemList(
              children: [
                for (final mode in StartupWindowMode.values)
                  shad.SelectItemButton<StartupWindowMode>(value: mode, child: Text(_labelFor(context, mode))),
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

  String _labelFor(BuildContext context, StartupWindowMode mode) => switch (mode) {
    StartupWindowMode.normal => context.l10n.startupWindowNormal,
    StartupWindowMode.minimized => context.l10n.startupWindowMinimized,
    StartupWindowMode.tray => Util.isMacos() ? context.l10n.startupWindowMenuBar : context.l10n.startupWindowTray,
  };
}
