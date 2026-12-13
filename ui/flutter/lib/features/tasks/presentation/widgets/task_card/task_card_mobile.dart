import 'dart:math' as math;

import 'package:flutter/material.dart' show Colors, Icons;
import 'package:flutter/widgets.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

import '../../../../../core/window/app_window_chrome.dart';
import '../../../../../shared/theme/app_design_tokens.dart';
import '../../../../../shared/theme/app_palette.dart';
import '../../../domain/task_record.dart';
import 'task_card_parts.dart';

class TaskCardMobile extends StatefulWidget {
  const TaskCardMobile({
    super.key,
    required this.task,
    this.expanded = false,
    required this.selected,
    required this.batchMode,
    required this.selectedInBatch,
    required this.onPressed,
    required this.onToggleBatch,
    this.onPause,
    this.onResume,
    this.onDelete,
    this.onOpen,
    this.onReveal,
    this.listeningForUpdate = false,
  });

  final TaskRecord task;
  final bool expanded;
  final bool selected;
  final bool batchMode;
  final bool selectedInBatch;
  final VoidCallback onPressed;
  final VoidCallback onToggleBatch;
  final VoidCallback? onPause;
  final VoidCallback? onResume;
  final VoidCallback? onDelete;
  final VoidCallback? onOpen;
  final VoidCallback? onReveal;
  final bool listeningForUpdate;

  @override
  State<TaskCardMobile> createState() => _TaskCardMobileState();
}

class _TaskCardMobileState extends State<TaskCardMobile> {
  bool _hovered = false;

  @override
  Widget build(BuildContext context) {
    final palette = AppPalette.of(context);
    final density = AppDensity.of(context);
    final isDark = shad.Theme.of(context).brightness == Brightness.dark;
    final borderColor = isDark ? palette.border : palette.border.withValues(alpha: 0.6);
    final baseColor = isDark ? palette.cardBg : palette.cardBg.withValues(alpha: 0.92);
    final hoverColor = palette.taskCardHoverBg;
    final radius = BorderRadius.circular(AppDesignTokens.controlRadius);
    final task = widget.task;
    // Batch mode trades the action column for the selection box.
    final actions = widget.batchMode ? const <Widget>[] : _buildActionButtons(task, palette, isDark);

    return MouseRegion(
      onEnter: (_) => setState(() => _hovered = true),
      onExit: (_) => setState(() => _hovered = false),
      child: GestureDetector(
        onTap: widget.onPressed,
        onDoubleTap: !widget.batchMode && !task.isGroup && task.status == TaskStatus.completed ? widget.onOpen : null,
        child: Container(
          key: const ValueKey('task-card-mobile-surface'),
          decoration: BoxDecoration(
            borderRadius: radius,
            boxShadow: widget.selected
                ? [BoxShadow(color: palette.taskCardSelectedBorder, blurRadius: 0, spreadRadius: 1)]
                : null,
          ),
          child: ClipRRect(
            borderRadius: radius,
            clipBehavior: Clip.hardEdge,
            child: Stack(
              children: [
                Positioned.fill(child: ColoredBox(color: baseColor)),
                if (_hovered)
                  Positioned.fill(
                    child: IgnorePointer(
                      child: ColoredBox(key: const ValueKey('task-card-hover-surface'), color: hoverColor),
                    ),
                  ),
                Positioned.fill(
                  child: IgnorePointer(
                    child: DecoratedBox(
                      decoration: BoxDecoration(
                        borderRadius: radius,
                        border: Border.all(color: _hovered ? palette.border : borderColor),
                      ),
                    ),
                  ),
                ),
                // The actions are positioned over the card instead of sitting in
                // the name row: their 48 dp touch area is taller than the row
                // itself, and a row that grows to 48 makes every card 30 px
                // taller than the list needs.
                actions.isEmpty
                    ? _content(density, palette, task, actions)
                    : Stack(
                        children: [
                          _content(density, palette, task, actions),
                          PositionedDirectional(
                            // The touch area ends where the row's content ends;
                            // the 8 px the visual box leaves on each side is the
                            // white space the target uses instead of an extra
                            // padding ring.
                            end: density.cardPadding.right,
                            top: math.max(
                              0,
                              density.cardPadding.top + (_nameRowHeight(density) - density.actionTapTarget) / 2,
                            ),
                            child: Row(mainAxisSize: MainAxisSize.min, children: actions),
                          ),
                        ],
                      ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  /// Height of the name row: the icon, which is the tallest thing in it.
  static double _nameRowHeight(AppDensity density) => density.cardIconSize;

  Widget _content(AppDensity density, AppPalette palette, TaskRecord task, List<Widget> actions) {
    return Padding(
      padding: density.cardPadding,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              AnimatedSize(
                duration: const Duration(milliseconds: 160),
                curve: Curves.easeOutCubic,
                child: widget.batchMode
                    ? Padding(
                        padding: const EdgeInsets.only(right: AppDesignTokens.checkboxLabelGap),
                        child: shad.Checkbox(
                          state: widget.selectedInBatch ? shad.CheckboxState.checked : shad.CheckboxState.unchecked,
                          onChanged: (_) => widget.onToggleBatch(),
                          borderColor: palette.border,
                          backgroundColor: palette.cardBg,
                        ),
                      )
                    : const SizedBox.shrink(),
              ),
              TaskCardIcon(task: task, expanded: widget.expanded),
              const SizedBox(width: 12),
              Expanded(
                child: MiddleEllipsisText(
                  text: task.name,
                  style: TextStyle(
                    color: palette.textPrimary,
                    fontSize: density.bodyFontSize,
                    fontWeight: FontWeight.w500,
                    height: 1.2,
                  ),
                ),
              ),
              if (widget.listeningForUpdate) ...[
                const TaskUpdateListeningIndicator(),
                const SizedBox(width: 6),
              ],
              // Reserve the column the actions are painted over, so a long name
              // never runs underneath them.
              if (actions.isNotEmpty)
                SizedBox(width: actions.length * density.actionTapTarget + AppDesignTokens.space8),
            ],
          ),
          if (task.status != TaskStatus.completed)
            TaskCardFooter(task: task, progressGap: 4, compact: true)
          else ...[
            const SizedBox(height: 8),
            TaskCardCompletedMeta(task: task, compact: true),
            const SizedBox(height: 10),
          ],
        ],
      ),
    );
  }

  List<Widget> _buildActionButtons(TaskRecord task, AppPalette palette, bool isDark) {
    final actions = task.isGroup && task.status != TaskStatus.completed
        ? [
            if (task.canPause) (Icons.pause, widget.onPause, 'pause'),
            if (task.canResume) (Icons.play_arrow, widget.onResume, 'resume'),
            (Icons.close, widget.onDelete, 'delete'),
          ]
        : switch (task.status) {
            TaskStatus.downloading => [
              (Icons.pause, widget.onPause, 'pause'),
              (Icons.close, widget.onDelete, 'delete'),
            ],
            TaskStatus.paused => [
              (Icons.play_arrow, widget.onResume, 'resume'),
              (Icons.close, widget.onDelete, 'delete'),
            ],
            TaskStatus.failed => [
              (Icons.refresh, widget.onResume, 'retry'),
              (Icons.delete_outline, widget.onDelete, 'delete'),
            ],
            TaskStatus.completed => [
              // Mobile has no file manager to reveal into, so the button opens
              // the finished file with its registered viewer instead. Web has
              // neither, and its file explorer stub only shows an error.
              if (AppWindowChrome.isDesktopWindow)
                (Icons.folder_open_outlined, widget.onReveal, 'reveal')
              else if (AppWindowChrome.opensFilesWithViewer)
                (Icons.folder_open_outlined, widget.onOpen, 'open'),
              (Icons.delete_outline, widget.onDelete, 'delete'),
            ],
          };

    return actions
        .map(
          (action) => TaskCardActionButton(
            key: ValueKey('task-card-action-${action.$3}'),
            icon: action.$1,
            color: palette.taskCardAction,
            onPressed: action.$2 ?? () {},
            hoverBackground: isDark ? palette.border : Colors.transparent,
          ),
        )
        .toList(growable: false);
  }
}
