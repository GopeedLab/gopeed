import 'package:flutter/material.dart' show Colors, Icons;
import 'package:flutter/widgets.dart';

import '../../../domain/task_record.dart';
import '../../../../../shared/theme/app_design_tokens.dart';
import '../../../../../shared/theme/app_palette.dart';
import '../../../../../shared/widgets/app_tooltip.dart';
import '../../../../../l10n/l10n.dart';
import '../../task_record_localizations.dart';
import '../task_failure_indicator.dart';
import '../task_progress_bar.dart';

class TaskCardProgressBar extends StatelessWidget {
  const TaskCardProgressBar({super.key, required this.task, this.height = 2});

  final TaskRecord task;
  final double height;

  @override
  Widget build(BuildContext context) {
    final palette = AppPalette.of(context);
    final fillColor = switch (task.status) {
      TaskStatus.failed => palette.error,
      TaskStatus.paused => palette.textMuted,
      TaskStatus.downloading || TaskStatus.completed => palette.brandProgress,
    };
    return TaskProgressBar(
      value: task.status == TaskStatus.completed ? 1.0 : task.progress,
      height: height,
      indeterminate: task.isIndeterminate,
      trackColor: palette.brandTrack,
      fillColor: fillColor,
      highlightStartColor: fillColor,
      highlightEndColor: fillColor,
      shimmer: task.status == TaskStatus.downloading && !task.waiting,
    );
  }
}

class TaskUpdateListeningIndicator extends StatelessWidget {
  const TaskUpdateListeningIndicator({super.key});

  @override
  Widget build(BuildContext context) {
    final palette = AppPalette.of(context);
    return AppTooltip(
      message: context.l10n.waitingForReplacementUrl,
      child: Icon(Icons.hearing, size: 15, color: palette.brandProgress),
    );
  }
}

class TaskCardIcon extends StatelessWidget {
  const TaskCardIcon({super.key, required this.task, this.expanded = false});

  final TaskRecord task;
  final bool expanded;

  @override
  Widget build(BuildContext context) {
    final palette = AppPalette.of(context);
    // Use the gap before the filename as part of the icon's touch target.
    final fileIcon = SizedBox.square(
      dimension: 44,
      child: Align(
        alignment: AlignmentDirectional.centerStart,
        child: Container(
          width: 32,
          height: 32,
          decoration: BoxDecoration(
            color: palette.taskCardIconBg,
            borderRadius: BorderRadius.circular(AppDesignTokens.controlRadius),
          ),
          child: Icon(task.icon, size: 20, color: palette.textSecondary),
        ),
      ),
    );

    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        if (task.isGroup) ...[
          Icon(expanded ? Icons.expand_more : Icons.chevron_right, size: 18, color: palette.textSecondary),
          const SizedBox(width: AppDesignTokens.space4),
        ],
        if (task.status == TaskStatus.failed) TaskFailureIndicator(task: task, fileIcon: fileIcon) else fileIcon,
      ],
    );
  }
}

class TaskCardFooter extends StatelessWidget {
  const TaskCardFooter({super.key, required this.task});

  final TaskRecord task;

  @override
  Widget build(BuildContext context) {
    final palette = AppPalette.of(context);
    final metaColor = palette.taskMeta;
    final statusText = switch (task.status) {
      TaskStatus.downloading => task.localizedRemaining(context.l10n) ?? context.l10n.downloading,
      TaskStatus.paused => task.localizedRemaining(context.l10n) ?? context.l10n.pause,
      TaskStatus.completed => context.l10n.completed,
      TaskStatus.failed => null,
    };

    return SizedBox(
      height: 10,
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.center,
        children: [
          Expanded(
            child: Text(
              task.total != null
                  ? '${task.downloaded} / ${task.total}'
                  : task.downloadedBytes == 0
                  ? context.l10n.unknownSize
                  : task.downloaded,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(color: metaColor, fontSize: 10, height: 1),
            ),
          ),
          const SizedBox(width: 12),
          if (task.speed != null) _TaskTransferSpeed(icon: Icons.south, value: task.speed!, color: metaColor),
          if (task.speed != null && (task.uploading || statusText != null)) ...[
            const SizedBox(width: 8),
            TickDivider(color: palette.progressTrack),
            const SizedBox(width: 8),
          ],
          if (task.uploading) _TaskTransferSpeed(icon: Icons.north, value: task.uploadSpeed!, color: metaColor),
          if (task.uploading && statusText != null) ...[
            const SizedBox(width: 8),
            TickDivider(color: palette.progressTrack),
            const SizedBox(width: 8),
          ],
          if (statusText != null)
            Text(
              statusText,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(color: metaColor, fontSize: 10, height: 1),
            ),
        ],
      ),
    );
  }
}

class TaskCardCompletedMeta extends StatelessWidget {
  const TaskCardCompletedMeta({super.key, required this.task});

  final TaskRecord task;

  @override
  Widget build(BuildContext context) {
    final palette = AppPalette.of(context);
    final metaColor = palette.taskMeta;

    return SizedBox(
      height: 10,
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.center,
        children: [
          Expanded(
            child: Text(
              task.total ?? task.downloaded,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(color: metaColor, fontSize: 10, height: 1),
            ),
          ),
          const SizedBox(width: 12),
          if (task.speed != null) ...[
            _TaskTransferSpeed(icon: Icons.south, value: task.speed!, color: metaColor),
            const SizedBox(width: 8),
            TickDivider(color: palette.progressTrack),
            const SizedBox(width: 8),
          ],
          if (task.uploading) ...[
            _TaskTransferSpeed(icon: Icons.north, value: task.uploadSpeed!, color: metaColor),
            const SizedBox(width: 8),
            TickDivider(color: palette.progressTrack),
            const SizedBox(width: 8),
          ],
          Text(context.l10n.completed, style: TextStyle(color: palette.taskMetaSubtle, fontSize: 10, height: 1)),
        ],
      ),
    );
  }
}

class _TaskTransferSpeed extends StatelessWidget {
  const _TaskTransferSpeed({required this.icon, required this.value, required this.color});

  final IconData icon;
  final String value;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Row(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.center,
      children: [
        Icon(icon, size: 10, color: color),
        const SizedBox(width: 2),
        Text(value, style: TextStyle(color: color, fontSize: 10, height: 1)),
      ],
    );
  }
}

class TickDivider extends StatelessWidget {
  const TickDivider({super.key, required this.color});

  final Color color;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: 4,
      height: 4,
      decoration: BoxDecoration(color: color, borderRadius: BorderRadius.circular(999)),
    );
  }
}

class TaskCardActionButton extends StatelessWidget {
  const TaskCardActionButton({
    super.key,
    required this.icon,
    required this.color,
    required this.onPressed,
    required this.hoverBackground,
    this.buttonSize = 21,
    this.iconSize = 14,
  });

  final IconData icon;
  final Color color;
  final VoidCallback onPressed;
  final Color hoverBackground;
  final double buttonSize;
  final double iconSize;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(left: 4),
      child: HoverActionButton(
        hoverBackground: hoverBackground,
        onPressed: onPressed,
        child: SizedBox(
          width: buttonSize,
          height: buttonSize,
          child: Center(
            child: Icon(icon, size: iconSize, color: color),
          ),
        ),
      ),
    );
  }
}

class HoverActionButton extends StatefulWidget {
  const HoverActionButton({super.key, required this.child, required this.onPressed, required this.hoverBackground});

  final Widget child;
  final VoidCallback onPressed;
  final Color hoverBackground;

  @override
  State<HoverActionButton> createState() => _HoverActionButtonState();
}

class _HoverActionButtonState extends State<HoverActionButton> {
  bool _hovered = false;

  @override
  Widget build(BuildContext context) {
    return MouseRegion(
      cursor: SystemMouseCursors.click,
      onEnter: (_) => setState(() => _hovered = true),
      onExit: (_) => setState(() => _hovered = false),
      child: GestureDetector(
        // Without an opaque hit area only the glyph pixels react, which leaves
        // most of a small action button dead on touch screens.
        behavior: HitTestBehavior.opaque,
        onTap: widget.onPressed,
        child: AnimatedContainer(
          duration: const Duration(milliseconds: 140),
          decoration: BoxDecoration(
            color: _hovered ? widget.hoverBackground : Colors.transparent,
            borderRadius: BorderRadius.circular(4),
          ),
          child: widget.child,
        ),
      ),
    );
  }
}
