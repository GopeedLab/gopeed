import 'package:flutter/widgets.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

import '../../../../l10n/l10n.dart';
import '../../../../shared/theme/app_design_tokens.dart';
import '../../../../shared/theme/app_palette.dart';
import '../../../../shared/widgets/app_copy_icon_button.dart';
import '../../../../shared/widgets/app_tooltip.dart';
import 'task_info_row.dart';

class TaskFailureDetails extends StatefulWidget {
  const TaskFailureDetails({super.key, required this.reason, required this.detail});

  final String reason;
  final String detail;

  @override
  State<TaskFailureDetails> createState() => _TaskFailureDetailsState();
}

class _TaskFailureDetailsState extends State<TaskFailureDetails> {
  bool _expanded = false;

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    if (widget.detail.trim().isEmpty) {
      return TaskInfoRow(label: l10n.error, value: widget.reason, error: true);
    }
    final palette = AppPalette.of(context);
    return TaskInfoRow.custom(
      label: l10n.error,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Semantics(
            expanded: _expanded,
            child: AppTooltip(
              message: l10n.taskDetailsInfoTab,
              child: shad.GhostButton(
                density: shad.ButtonDensity.compact,
                onPressed: () => setState(() => _expanded = !_expanded),
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Flexible(
                      child: Text(widget.reason, style: TextStyle(color: palette.error, fontSize: 12, height: 1.35)),
                    ),
                    const SizedBox(width: AppDesignTokens.space4),
                    Icon(
                      _expanded ? shad.LucideIcons.chevronUp : shad.LucideIcons.chevronDown,
                      size: 14,
                      color: palette.textSecondary,
                    ),
                  ],
                ),
              ),
            ),
          ),
          if (_expanded) ...[
            const SizedBox(height: AppDesignTokens.space4),
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Expanded(
                  child: Padding(
                    padding: const EdgeInsets.only(top: AppDesignTokens.space4),
                    child: Text(
                      widget.detail,
                      style: TextStyle(color: palette.textSecondary, fontSize: 12, height: 1.4),
                    ),
                  ),
                ),
                const SizedBox(width: AppDesignTokens.space8),
                AppCopyIconButton(text: widget.detail, dimension: 24),
              ],
            ),
          ],
        ],
      ),
    );
  }
}
