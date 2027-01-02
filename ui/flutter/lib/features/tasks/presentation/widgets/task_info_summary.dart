import 'package:flutter/widgets.dart';

import '../../../../l10n/l10n.dart';
import '../../../../shared/theme/app_design_tokens.dart';
import '../../../../shared/theme/app_palette.dart';
import '../../domain/task_record.dart';
import '../task_record_localizations.dart';
import 'task_failure_details.dart';
import 'task_failure_indicator.dart';
import 'task_info_row.dart';

class TaskInfoSummary extends StatelessWidget {
  const TaskInfoSummary({super.key, required this.task, this.compact = false, this.nameAction});

  final TaskRecord? task;
  final bool compact;
  final Widget? nameAction;

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    final task = this.task;
    final completed = task?.status == TaskStatus.completed;
    final remaining = task?.localizedRemaining(l10n);
    var size = task?.downloaded;
    if (task?.total case final total?) {
      size = completed ? total : '$size / $total';
    }
    final spacing = compact ? AppDesignTokens.space8 : 14.0;
    final failureReason = compact ? null : task?.localizedFailure(l10n);
    Widget row({required String label, required String? value, bool error = false}) =>
        TaskInfoRow(label: label, value: value ?? '', error: error, bottomPadding: spacing);
    final nameValue = task?.name ?? '';
    final nameRow = nameAction == null
        ? TaskInfoRow(label: l10n.name, value: nameValue, bottomPadding: spacing, scrollValue: compact)
        : TaskInfoRow.custom(
            label: l10n.name,
            bottomPadding: spacing,
            child: Row(
              children: [
                Expanded(
                  child: Text(
                    nameValue,
                    style: TextStyle(color: AppPalette.of(context).textPrimary, fontSize: 12, height: 1.35),
                  ),
                ),
                const SizedBox(width: 8),
                nameAction!,
              ],
            ),
          );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        nameRow,
        if (compact && task != null && task.status == TaskStatus.failed)
          TaskInfoRow.custom(
            label: l10n.status,
            bottomPadding: spacing,
            child: Align(
              alignment: AlignmentDirectional.centerStart,
              child: TaskFailureIndicator(task: task),
            ),
          )
        else
          row(label: l10n.status, value: task?.localizedStatus(l10n), error: task?.status == TaskStatus.failed),
        if (task case TaskRecord(:final id, error: final error?) when failureReason != null)
          TaskFailureDetails(
            key: ValueKey((id, error.code, error.detail)),
            reason: failureReason,
            detail: error.detail,
          ),
        row(label: l10n.size, value: size),
        if (compact || task?.speed != null) row(label: l10n.speed, value: task?.speed),
        if (task?.uploading == true) row(label: l10n.uploadSpeed, value: task?.uploadSpeed),
        if (completed)
          row(label: l10n.downloadDuration, value: task?.localizedDownloadDuration(l10n) ?? (compact ? '' : '—'))
        else if (task?.status == TaskStatus.paused)
          row(label: l10n.remaining, value: compact ? '' : '—')
        else if (compact || remaining != null)
          row(label: l10n.remaining, value: compact && task?.waiting == true ? null : remaining),
      ],
    );
  }
}
