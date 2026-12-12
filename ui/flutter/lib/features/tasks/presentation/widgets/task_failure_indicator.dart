import 'package:flutter/material.dart' show Icons;
import 'package:flutter/widgets.dart';

import '../../../../l10n/l10n.dart';
import '../../../../shared/theme/app_palette.dart';
import '../../../../shared/widgets/app_tooltip.dart';
import '../../domain/task_record.dart';
import '../task_record_localizations.dart';

class TaskFailureIndicator extends StatelessWidget {
  const TaskFailureIndicator({super.key, required this.task, this.size = 16});

  final TaskRecord task;
  final double size;

  @override
  Widget build(BuildContext context) {
    final palette = AppPalette.of(context);
    final l10n = context.l10n;
    return AppTooltip(
      message: task.localizedFailure(l10n) ?? l10n.taskFailed,
      triggerMode: TooltipTriggerMode.tap,
      preferBelow: false,
      focusable: true,
      child: SizedBox.square(
        dimension: size,
        child: Center(child: Icon(Icons.error_outline_rounded, size: 16, color: palette.error)),
      ),
    );
  }
}
