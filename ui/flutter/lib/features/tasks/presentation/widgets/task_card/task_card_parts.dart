import 'dart:math' as math;

import 'package:flutter/material.dart' show Colors, Icons;
import 'package:flutter/widgets.dart';

import '../../../domain/task_record.dart';
import '../../../../../shared/theme/app_design_tokens.dart';
import '../../../../../shared/theme/app_palette.dart';
import '../../../../../shared/widgets/app_tooltip.dart';
import '../../../../../shared/widgets/single_line_text_measure.dart';
import '../../../../../l10n/l10n.dart';
import '../../task_record_localizations.dart';
import '../task_failure_indicator.dart';
import '../task_progress_bar.dart';
import 'task_meta_plan.dart';
import 'task_name_ellipsis.dart';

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
    final density = AppDensity.of(context);

    return Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        if (task.isGroup) ...[
          Icon(
            expanded ? Icons.expand_more : Icons.chevron_right,
            size: density.cardIconGlyphSize,
            color: palette.textSecondary,
          ),
          const SizedBox(width: AppDesignTokens.space4),
        ],
        SizedBox(
          width: density.cardIconSize,
          height: density.cardIconSize,
          child: ClipRRect(
            borderRadius: BorderRadius.circular(AppDesignTokens.controlRadius),
            clipBehavior: Clip.hardEdge,
            child: ColoredBox(
              color: palette.taskCardIconBg,
              child: Center(
                child: Icon(task.icon, size: density.cardIconGlyphSize, color: palette.textSecondary),
              ),
            ),
          ),
        ),
      ],
    );
  }
}

class TaskCardFooter extends StatelessWidget {
  const TaskCardFooter({super.key, required this.task, this.progressGap = 6, this.compact = false});

  static const bottomPadding = 10.0;

  /// Space between the progress bar and the meta line. Tight enough that a
  /// 72 px desktop row still fits a name, the bar and the meta line, and the
  /// row grows from there when the system text size does.
  static const metaGap = 4.0;

  final TaskRecord task;
  final double progressGap;

  /// True on the phone layout: it shows exactly two values at the two ends of
  /// the line instead of dropping values from a wide set.
  final bool compact;

  @override
  Widget build(BuildContext context) {
    final failed = task.status == TaskStatus.failed;
    final density = AppDensity.of(context);
    // Center the failure icon on the last line of the meta text, whatever the
    // text size is, then include the space around that line in the tap target
    // without moving the progress bar on failure.
    final metaHeight = density.metaFontSize * density.metaLineHeight;
    final indicatorBottom = bottomPadding - (TaskFailureIndicator.footerSize - metaHeight) / 2;
    // Line the icon up with the vertical center of the action column, whose
    // box is as wide as the touch target; it was drawn for a 21 px action box.
    final indicatorEnd = failed ? math.max(0.0, density.actionTapTarget / 2 - 10) : 0.0;
    // The meta text stops before the reserved slot the icon occupies.
    final metaEnd = failed ? indicatorEnd + TaskFailureIndicator.iconInset : 0.0;
    return Stack(
      children: [
        Column(
          mainAxisSize: MainAxisSize.min,
          // Stretch, so the meta line uses the card's full width instead of
          // being centered.
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            SizedBox(height: progressGap),
            TaskCardProgressBar(task: task),
            const SizedBox(height: metaGap),
            Padding(
              padding: EdgeInsetsDirectional.only(end: metaEnd, bottom: bottomPadding),
              child: compact ? _TaskCompactMeta(task: task) : _TaskCardProgressMeta(task: task),
            ),
          ],
        ),
        if (failed)
          PositionedDirectional(
            end: indicatorEnd,
            bottom: indicatorBottom,
            child: TaskFailureIndicator(task: task, inFooter: true),
          ),
      ],
    );
  }
}

class _TaskCardProgressMeta extends StatelessWidget {
  const _TaskCardProgressMeta({required this.task});

  final TaskRecord task;

  @override
  Widget build(BuildContext context) {
    final statusText = switch (task.status) {
      TaskStatus.downloading => task.localizedRemaining(context.l10n) ?? context.l10n.downloading,
      TaskStatus.paused => task.localizedRemaining(context.l10n) ?? context.l10n.pause,
      TaskStatus.completed => context.l10n.completed,
      TaskStatus.failed => null,
    };

    return _TaskMetaLine(
      size: task.total != null
          ? '${task.downloaded} / ${task.total}'
          : task.downloadedBytes == 0
          ? context.l10n.unknownSize
          : task.downloaded,
      sizeCompact: _percentLabel(task),
      speed: task.speed,
      uploadSpeed: task.uploading ? task.uploadSpeed : null,
      status: statusText,
      // A task that is only uploading (a seeding torrent) gives the download
      // speed up first, not the upload one.
      seeding: task.isSeeding || (task.uploading && task.speed == null),
    );
  }
}

class TaskCardCompletedMeta extends StatelessWidget {
  const TaskCardCompletedMeta({super.key, required this.task, this.compact = false});

  final TaskRecord task;

  /// See [TaskCardFooter.compact].
  final bool compact;

  @override
  Widget build(BuildContext context) {
    if (compact) return _TaskCompactMeta(task: task);
    return _TaskMetaLine(
      size: task.total ?? task.downloaded,
      sizeCompact: _percentLabel(task),
      speed: task.speed,
      uploadSpeed: task.uploading ? task.uploadSpeed : null,
      status: context.l10n.completed,
      seeding: task.uploading,
    );
  }
}

/// The phone meta line: the total size at the start, one value at the end, and
/// the white space between them.
///
/// The progress bar above already shows how far the task got, so the phone card
/// shows the two things it cannot: what is being downloaded and how fast. The
/// transferred/total pair, the percentage, the remaining time and the secondary
/// speed stay in the task details, even when the line would have room for them.
class _TaskCompactMeta extends StatelessWidget {
  const _TaskCompactMeta({required this.task});

  final TaskRecord task;

  @override
  Widget build(BuildContext context) {
    final l10n = context.l10n;
    final palette = AppPalette.of(context);
    final density = AppDensity.of(context);
    // The same style the wide meta line uses, so the two layouts read alike.
    final style = DefaultTextStyle.of(context).style.merge(
      TextStyle(
        color: palette.taskMeta,
        fontSize: density.metaFontSize,
        height: density.metaLineHeight,
        fontFeatures: const [FontFeature.tabularFigures()],
      ),
    );
    final size = task.total ?? (task.downloadedBytes == 0 ? l10n.unknownSize : task.downloaded);
    final value = _compactValue(l10n);
    return Row(
      crossAxisAlignment: CrossAxisAlignment.center,
      children: [
        Expanded(
          child: Text(size, maxLines: 1, softWrap: false, overflow: TextOverflow.ellipsis, style: style),
        ),
        if (value != null) ...[const SizedBox(width: taskMetaGroupGap), _metaValueWidget(value, style)],
      ],
    );
  }

  /// The single value on the right: the rate that matters, or the state. A
  /// failed task shows its error icon instead, which the footer keeps in the
  /// corner of the line.
  TaskMetaValue? _compactValue(AppLocalizations l10n) {
    switch (task.status) {
      case TaskStatus.completed:
        return TaskMetaValue(text: l10n.completed);
      case TaskStatus.paused:
        return TaskMetaValue(text: task.localizedRemaining(l10n) ?? l10n.pause);
      case TaskStatus.failed:
        return null;
      case TaskStatus.downloading:
        if (task.waiting) return TaskMetaValue(text: l10n.waiting);
        // A torrent that is only uploading is seeding: the upload speed is the
        // only rate it has. A task that downloads and uploads at the same time
        // shows the download speed, which is the one that finishes it.
        if (task.isSeeding || (task.uploading && task.speed == null)) {
          return task.uploadSpeed == null ? null : TaskMetaValue(icon: Icons.north, text: task.uploadSpeed!);
        }
        if (task.speed != null) return TaskMetaValue(icon: Icons.south, text: task.speed!);
        return TaskMetaValue(text: l10n.downloading);
    }
  }
}

/// The percentage of a task, used in place of the transferred bytes when the
/// card is too narrow for both values.
String? _percentLabel(TaskRecord task) {
  final progress = task.progress;
  if (progress == null) return null;
  return '${(progress.clamp(0.0, 1.0) * 100).round()}%';
}

/// One meta line under a task name: the transferred size on the left, the
/// speeds and the status on the right, on a single line.
///
/// The line never wraps and never changes height, so a speed whose digits move
/// does not move the rows below it. When the full line does not fit, values are
/// dropped in the order the review asked for instead: the upload speed first
/// (the download speed first while seeding), then the transferred bytes become
/// a percentage, then the status goes. Only if even that does not fit are the
/// remaining texts ellipsised, which a phone at the largest system text size
/// can still hit.
class _TaskMetaLine extends StatelessWidget {
  const _TaskMetaLine({
    required this.size,
    this.sizeCompact,
    this.speed,
    this.uploadSpeed,
    this.status,
    this.seeding = false,
  });

  final String size;

  /// Short form of [size], e.g. `54%`, shown before the size is dropped.
  final String? sizeCompact;
  final String? speed;
  final String? uploadSpeed;
  final String? status;

  /// Whether the upload speed outranks the download speed.
  final bool seeding;

  @override
  Widget build(BuildContext context) {
    final palette = AppPalette.of(context);
    final density = AppDensity.of(context);
    // Resolve against the ambient text style here, once: a `Text` inherits the
    // default style's family and letter spacing, and a line measured with the
    // bare style would come out a few pixels narrower than it paints.
    final style = DefaultTextStyle.of(context).style.merge(
      TextStyle(
        color: palette.taskMeta,
        fontSize: density.metaFontSize,
        height: density.metaLineHeight,
        // Equal digit widths, so a speed that ticks between 9.9 and 10.0 MB/s
        // does not shift the values next to it.
        fontFeatures: const [FontFeature.tabularFigures()],
      ),
    );
    final separatorColor = palette.progressTrack;
    return LayoutBuilder(
      builder: (context, constraints) {
        // One painter for every candidate of this layout, disposed before the
        // row is built: the candidates measure the same strings and a painter
        // per candidate was both slow and never released.
        final measure = SingleLineTextMeasure(
          style: style,
          textScaler: MediaQuery.textScalerOf(context),
          textDirection: Directionality.of(context),
        );
        final TaskMetaPlan plan;
        try {
          plan = planTaskMeta(
            TaskMetaFields(
              size: size,
              sizeCompact: sizeCompact,
              speed: speed,
              uploadSpeed: uploadSpeed,
              status: status,
              seeding: seeding,
            ),
            maxWidth: constraints.maxWidth,
            measureText: measure.text,
            measureValue: (value) {
              if (value.icon == null) return measure.text(value.text);
              return density.metaIconSize + _speedIconGap + measure.text(value.text);
            },
          );
        } finally {
          measure.dispose();
        }
        return _buildRow(plan, style, separatorColor);
      },
    );
  }

  Widget _buildRow(TaskMetaPlan plan, TextStyle style, Color separatorColor) {
    final sizeText = plan.size == null
        ? null
        : Text(plan.size!, maxLines: 1, softWrap: false, overflow: TextOverflow.ellipsis, style: style);
    final values = <Widget>[
      for (final (index, value) in plan.values.indexed) ...[
        if (index > 0) _MetaSeparator(color: separatorColor),
        _metaValueWidget(value, style),
      ],
    ];
    final trailing = values.isEmpty ? null : Row(mainAxisSize: MainAxisSize.min, children: values);
    if (plan.overflow) {
      // Even the smallest combination is wider than the card: let both groups
      // shrink instead of painting outside the card.
      return Row(
        crossAxisAlignment: CrossAxisAlignment.center,
        children: [
          if (sizeText != null) ...[Flexible(child: sizeText), const SizedBox(width: taskMetaGroupGap)],
          if (trailing != null) Flexible(child: trailing),
        ],
      );
    }
    return Row(
      crossAxisAlignment: CrossAxisAlignment.center,
      children: [
        // The bytes start the line and the speed group ends it, so the two
        // groups line up with the ends of the progress bar above them.
        if (sizeText != null) ...[sizeText, const SizedBox(width: taskMetaGroupGap)],
        if (trailing != null)
          Expanded(
            child: Align(alignment: AlignmentDirectional.centerEnd, child: trailing),
          ),
      ],
    );
  }
}

/// Gap between a speed arrow and its value.
const double _speedIconGap = 2;

Widget _metaValueWidget(TaskMetaValue value, TextStyle style) {
  final icon = value.icon;
  if (icon == null) {
    return Text(value.text, maxLines: 1, overflow: TextOverflow.ellipsis, style: style);
  }
  // The same style the line was measured with, so a value that was measured to
  // fit actually fits instead of overflowing by the difference between the two.
  return _TaskTransferSpeed(icon: icon, value: value.text, style: style);
}

class _MetaSeparator extends StatelessWidget {
  const _MetaSeparator({required this.color});

  final Color color;

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      width: taskMetaSeparatorWidth,
      child: Row(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [TickDivider(color: color)],
      ),
    );
  }
}

class _TaskTransferSpeed extends StatelessWidget {
  const _TaskTransferSpeed({required this.icon, required this.value, required this.style});

  final IconData icon;
  final String value;

  /// The meta line style, tabular figures included: measuring and painting have
  /// to agree to the pixel or the line overflows.
  final TextStyle style;

  @override
  Widget build(BuildContext context) {
    return Row(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.center,
      children: [
        Icon(icon, size: AppDensity.of(context).metaIconSize, color: style.color),
        const SizedBox(width: _speedIconGap),
        Text(value, maxLines: 1, softWrap: false, style: style),
      ],
    );
  }
}

/// A single-line text that keeps the beginning and the extension of a long
/// name and ellipsises the middle instead.
///
/// A task list is scanned by the file name: two files that only differ at the
/// end still have to be told apart, which a trailing ellipsis throws away.
class MiddleEllipsisText extends StatelessWidget {
  const MiddleEllipsisText({super.key, required this.text, required this.style});

  final String text;
  final TextStyle style;

  @override
  Widget build(BuildContext context) {
    return LayoutBuilder(
      builder: (context, constraints) {
        final maxWidth = constraints.maxWidth;
        if (!maxWidth.isFinite) {
          return Text(text, maxLines: 1, softWrap: false, style: style);
        }
        // A Text merges its style with the default one; measure the merge, or
        // the shortened name comes out wider than the space it was cut for.
        // The same painter serves the whole binary search and is released here.
        final measure = SingleLineTextMeasure(
          style: DefaultTextStyle.of(context).style.merge(style),
          textScaler: MediaQuery.textScalerOf(context),
          textDirection: Directionality.of(context),
        );
        try {
          if (measure.text(text) <= maxWidth) {
            return Text(text, maxLines: 1, softWrap: false, overflow: TextOverflow.ellipsis, style: style);
          }
          return Text(
            middleEllipsisName(text, maxWidth: maxWidth, measure: measure.text),
            maxLines: 1,
            softWrap: false,
            overflow: TextOverflow.ellipsis,
            style: style,
          );
        } finally {
          measure.dispose();
        }
      },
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
    this.buttonSize,
    this.iconSize,
    this.tapTarget,
  });

  final IconData icon;
  final Color color;
  final VoidCallback onPressed;
  final Color hoverBackground;

  /// Visual box of the icon; defaults to the current [AppDensity].
  final double? buttonSize;

  /// Defaults to the current [AppDensity].
  final double? iconSize;

  /// Touch area around the visual box, which is larger on a touch screen.
  final double? tapTarget;

  @override
  Widget build(BuildContext context) {
    final density = AppDensity.of(context);
    final visualSize = buttonSize ?? density.actionButtonSize;
    final hitSize = tapTarget ?? density.actionTapTarget;
    return HoverActionButton(
      hoverBackground: hoverBackground,
      onPressed: onPressed,
      child: SizedBox(
        width: hitSize,
        height: hitSize,
        child: Center(
          child: SizedBox(
            width: visualSize,
            height: visualSize,
            child: Center(
              child: Icon(icon, size: iconSize ?? density.actionIconSize, color: color),
            ),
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
