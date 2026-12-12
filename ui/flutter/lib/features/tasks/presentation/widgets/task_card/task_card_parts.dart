import 'dart:math' as math;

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
  const TaskCardFooter({super.key, required this.task, this.progressGap = 6});

  static const bottomPadding = 10.0;

  final TaskRecord task;
  final double progressGap;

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
          // Stretch, so a meta line that wrapped to two lines starts at the
          // card's leading edge instead of being centered.
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            SizedBox(height: progressGap),
            TaskCardProgressBar(task: task),
            const SizedBox(height: 6),
            Padding(
              padding: EdgeInsetsDirectional.only(
                end: metaEnd,
                bottom: bottomPadding,
              ),
              child: _TaskCardProgressMeta(task: task),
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
      speed: task.speed,
      uploadSpeed: task.uploading ? task.uploadSpeed : null,
      status: statusText,
    );
  }
}

class TaskCardCompletedMeta extends StatelessWidget {
  const TaskCardCompletedMeta({super.key, required this.task});

  final TaskRecord task;

  @override
  Widget build(BuildContext context) {
    return _TaskMetaLine(
      size: task.total ?? task.downloaded,
      speed: task.speed,
      uploadSpeed: task.uploading ? task.uploadSpeed : null,
      status: context.l10n.completed,
    );
  }
}

/// One meta line under a task name: the transferred size on the left, then the
/// speeds and the status.
///
/// A large system text size can make the trailing values wider than the space
/// the card has, so they move to their own line, inside a [Wrap], instead of
/// overflowing the card. The values are measured first, which keeps the single
/// line that the desktop list was drawn with whenever it still fits.
class _TaskMetaLine extends StatelessWidget {
  const _TaskMetaLine({required this.size, this.speed, this.uploadSpeed, this.status});

  final String size;
  final String? speed;
  final String? uploadSpeed;
  final String? status;

  @override
  Widget build(BuildContext context) {
    final palette = AppPalette.of(context);
    final density = AppDensity.of(context);
    final metaColor = palette.taskMeta;
    final style = TextStyle(color: metaColor, fontSize: density.metaFontSize, height: density.metaLineHeight);
    final values = <_MetaValue>[
      if (speed != null) _MetaValue(Icons.south, speed!),
      if (uploadSpeed != null) _MetaValue(Icons.north, uploadSpeed!),
      if (status != null) _MetaValue(null, status!),
    ];
    final sizeText = Text(size, maxLines: 1, overflow: TextOverflow.ellipsis, style: style);
    if (values.isEmpty) {
      return sizeText;
    }

    final measure = _MetaMeasure(context, style, density.metaIconSize);
    var trailing = 0.0;
    for (final value in values) {
      trailing += measure.value(value);
    }
    trailing += (values.length - 1) * _MetaSeparator.width;
    final separatorColor = palette.progressTrack;

    return LayoutBuilder(
      builder: (context, constraints) {
        final fits = measure.text(size) + _MetaSeparator.gapBefore + trailing <= constraints.maxWidth;
        if (fits) {
          return Row(
            crossAxisAlignment: CrossAxisAlignment.center,
            children: [
              Expanded(child: sizeText),
              const SizedBox(width: _MetaSeparator.gapBefore),
              for (final (index, value) in values.indexed) ...[
                if (index > 0) _MetaSeparator(color: separatorColor),
                _metaValueWidget(value, style, metaColor),
              ],
            ],
          );
        }
        // Not enough room on one line: the size keeps its own line and the
        // values wrap among themselves, so nothing is ever clipped.
        return Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          mainAxisSize: MainAxisSize.min,
          children: [
            sizeText,
            const SizedBox(height: 4),
            Wrap(
              spacing: 8,
              runSpacing: 2,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [
                for (final (index, value) in values.indexed) ...[
                  if (index > 0) _MetaSeparator(color: separatorColor, padded: false),
                  _metaValueWidget(value, style, metaColor),
                ],
              ],
            ),
          ],
        );
      },
    );
  }
}

Widget _metaValueWidget(_MetaValue value, TextStyle style, Color color) {
  final icon = value.icon;
  if (icon == null) {
    return Text(value.text, maxLines: 1, overflow: TextOverflow.ellipsis, style: style);
  }
  return _TaskTransferSpeed(icon: icon, value: value.text, color: color);
}

class _MetaValue {
  const _MetaValue(this.icon, this.text);

  /// Null for a plain text value, e.g. the status.
  final IconData? icon;
  final String text;
}

/// Width of the values on a meta line, measured the way the [Text] widgets
/// will lay them out: with the system text scale applied.
class _MetaMeasure {
  _MetaMeasure(BuildContext context, this.style, this.iconSize)
    : _textScaler = MediaQuery.textScalerOf(context),
      _textDirection = Directionality.of(context);

  final TextStyle style;
  final double iconSize;
  final TextScaler _textScaler;
  final TextDirection _textDirection;

  double text(String value) {
    final painter = TextPainter(
      text: TextSpan(text: value, style: style),
      maxLines: 1,
      textDirection: _textDirection,
      textScaler: _textScaler,
    )..layout();
    return painter.width;
  }

  double value(_MetaValue value) {
    if (value.icon == null) return text(value.text);
    return iconSize + 2 + text(value.text);
  }
}

class _MetaSeparator extends StatelessWidget {
  const _MetaSeparator({required this.color, this.padded = true});

  final Color color;

  /// Whether to reserve the gaps as part of the widget, which a [Row] needs;
  /// a [Wrap] spaces its children itself.
  final bool padded;

  /// 8 px, the dot, and 8 px again.
  static const double width = 20;

  /// Space between the size and the first value.
  static const double gapBefore = 12;

  @override
  Widget build(BuildContext context) {
    final dot = TickDivider(color: color);
    if (!padded) return dot;
    return SizedBox(width: width, child: Row(mainAxisAlignment: MainAxisAlignment.center, children: [dot]));
  }
}

class _TaskTransferSpeed extends StatelessWidget {
  const _TaskTransferSpeed({required this.icon, required this.value, required this.color});

  final IconData icon;
  final String value;
  final Color color;

  @override
  Widget build(BuildContext context) {
    final density = AppDensity.of(context);
    return Row(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.center,
      children: [
        Icon(icon, size: density.metaIconSize, color: color),
        const SizedBox(width: 2),
        Text(
          value,
          style: TextStyle(color: color, fontSize: density.metaFontSize, height: density.metaLineHeight),
        ),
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
