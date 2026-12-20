import 'package:flutter/material.dart' show Icons;
import 'package:flutter/widgets.dart';

import '../../../../l10n/l10n.dart';
import '../../../../shared/theme/app_design_tokens.dart';
import '../../../../shared/theme/app_palette.dart';
import '../../../../shared/widgets/app_tooltip.dart';
import '../../domain/task_record.dart';
import '../task_record_localizations.dart';

class TaskFailureIndicator extends StatelessWidget {
  const TaskFailureIndicator({super.key, required this.task, this.inFooter = false});

  final TaskRecord task;
  final bool inFooter;

  @override
  Widget build(BuildContext context) {
    final palette = AppPalette.of(context);
    final l10n = context.l10n;
    return AppTooltip(
      message: task.localizedFailure(l10n) ?? l10n.taskFailed,
      triggerMode: TooltipTriggerMode.tap,
      preferBelow: inFooter,
      focusable: true,
      child: inFooter
          ? MouseRegion(
              cursor: SystemMouseCursors.click,
              child: Padding(
                padding: const EdgeInsetsDirectional.fromSTEB(AppDesignTokens.space12, AppDesignTokens.space8, 0, 10),
                child: Text(
                  l10n.failed,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    color: palette.error,
                    fontSize: AppDensity.of(context).metaFontSize,
                    height: AppDensity.of(context).metaLineHeight,
                    decoration: TextDecoration.underline,
                    decorationColor: palette.error,
                  ),
                ),
              ),
            )
          : Icon(Icons.error_outline_rounded, size: 16, color: palette.error),
    );
  }
}
