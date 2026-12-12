import 'package:flutter/material.dart' show Icons;
import 'package:flutter/widgets.dart';

import '../../../../l10n/l10n.dart';
import '../../../../shared/theme/app_palette.dart';
import '../../../../shared/widgets/app_tooltip.dart';
import '../../domain/task_record.dart';
import '../task_record_localizations.dart';

class TaskFailureIndicator extends StatelessWidget {
  const TaskFailureIndicator({super.key, required this.task, this.fileIcon});

  final TaskRecord task;
  final Widget? fileIcon;

  @override
  Widget build(BuildContext context) {
    final palette = AppPalette.of(context);
    final l10n = context.l10n;
    final icon = Icon(Icons.error_rounded, size: 16, color: palette.error);
    return AppTooltip(
      message: task.localizedFailure(l10n) ?? l10n.taskFailed,
      triggerMode: TooltipTriggerMode.tap,
      preferBelow: false,
      focusable: true,
      child: fileIcon == null
          ? icon
          : Stack(
              children: [
                fileIcon!,
                PositionedDirectional(
                  end: 5,
                  bottom: 0,
                  child: DecoratedBox(
                    decoration: BoxDecoration(color: palette.cardBg, shape: BoxShape.circle),
                    child: icon,
                  ),
                ),
              ],
            ),
    );
  }
}
