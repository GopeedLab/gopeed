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

  /// Space between the progress bar and the meta line. Tight enough that a
  /// 72 px desktop row still fits a name, the bar and the meta line, and the
  /// row grows from there when the system text size does.
  static const metaGap = 4.0;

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
          // Stretch, so the meta line uses the card's full width instead of
          // being centered.
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            SizedBox(height: progressGap),
            TaskCardProgressBar(task: task),
            const SizedBox(height: metaGap),
            Padding(
              padding: EdgeInsetsDirectional.only(end: metaEnd, bottom: bottomPadding),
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
      sizeCompact: _percentLabel(task),
      speed: task.speed,
      uploadSpeed: task.uploading ? task.uploadSpeed : null,
      status: statusText,
      // A task that is only uploading (a seeding torrent) gives the download
      // speed up first, not the upload one.
      seeding: task.uploading && task.speed == null,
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
      sizeCompact: _percentLabel(task),
      speed: task.speed,
      uploadSpeed: task.uploading ? task.uploadSpeed : null,
      status: context.l10n.completed,
      seeding: task.uploading,
    );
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
    final metaColor = palette.taskMeta;
    // Resolve against the ambient text style here, once: a `Text` inherits the
    // default style's family and letter spacing, and a line measured with the
    // bare style would come out a few pixels narrower than it paints.
    final style = DefaultTextStyle.of(context).style.merge(
      TextStyle(
        color: metaColor,
        fontSize: density.metaFontSize,
        height: density.metaLineHeight,
        // Equal digit widths, so a speed that ticks between 9.9 and 10.0 MB/s
        // does not shift the values next to it.
        fontFeatures: const [FontFeature.tabularFigures()],
      ),
    );
    final measure = _MetaMeasure(context, style, density.metaIconSize);
    final separatorColor = palette.progressTrack;
    final speedValue = speed == null ? null : _MetaValue(Icons.south, speed!);
    final uploadValue = uploadSpeed == null ? null : _MetaValue(Icons.north, uploadSpeed!);
    final statusValue = status == null ? null : _MetaValue(null, status!);

    final primary = seeding ? uploadValue : speedValue;
    final secondary = seeding ? speedValue : uploadValue;
    final compact = sizeCompact != null && sizeCompact != size ? sizeCompact : null;

    // From the fullest line to the smallest one, in the drop order above. The
    // download speed is the last thing to go, so once the size itself no longer
    // fits it is the size that leaves the line, not the speed.
    final candidates = <_MetaCandidate>[
      _MetaCandidate(size, [primary, secondary, statusValue].nonNulls.toList(growable: false)),
      if (secondary != null) _MetaCandidate(size, [primary, statusValue].nonNulls.toList(growable: false)),
      if (compact != null) _MetaCandidate(compact, [primary, secondary, statusValue].nonNulls.toList(growable: false)),
      if (compact != null && secondary != null)
        _MetaCandidate(compact, [primary, statusValue].nonNulls.toList(growable: false)),
      if (compact != null) _MetaCandidate(compact, [primary].nonNulls.toList(growable: false)),
      if (primary != null) _MetaCandidate('', [primary]),
      _MetaCandidate(compact ?? size, const []),
    ];

    return LayoutBuilder(
      builder: (context, constraints) {
        for (final candidate in candidates) {
          if (_fits(candidate, measure, constraints.maxWidth)) {
            return _buildRow(candidate, style, metaColor, separatorColor, constrain: false);
          }
        }
        // Even the smallest combination is wider than the card: let the size
        // and the last value shrink instead of painting outside the card.
        return _buildRow(candidates.last, style, metaColor, separatorColor, constrain: true);
      },
    );
  }

  static bool _fits(_MetaCandidate candidate, _MetaMeasure measure, double maxWidth) {
    var width = candidate.size.isEmpty ? 0.0 : measure.text(candidate.size);
    for (final (index, value) in candidate.values.indexed) {
      if (index == 0) {
        if (candidate.size.isNotEmpty) width += _MetaSeparator.gapBefore;
      } else {
        width += _MetaSeparator.width;
      }
      width += measure.value(value);
    }
    return width <= maxWidth;
  }

  Widget _buildRow(
    _MetaCandidate candidate,
    TextStyle style,
    Color metaColor,
    Color separatorColor, {
    required bool constrain,
  }) {
    final hasSize = candidate.size.isNotEmpty;
    final sizeText = Text(candidate.size, maxLines: 1, softWrap: false, overflow: TextOverflow.ellipsis, style: style);
    final values = [
      for (final (index, value) in candidate.values.indexed) ...[
        if (index == 0)
          // The gap only exists when there is something on the left to part
          // from; a speed that had to take the whole line starts at the edge.
          SizedBox(width: hasSize ? _MetaSeparator.gapBefore : 0)
        else
          _MetaSeparator(color: separatorColor),
        _metaValueWidget(value, style),
      ],
    ];
    return Row(
      crossAxisAlignment: CrossAxisAlignment.center,
      children: [
        if (hasSize) ...[
          if (constrain) Flexible(child: sizeText) else sizeText,
        ],
        if (constrain && values.isNotEmpty)
          Flexible(
            child: Row(mainAxisSize: MainAxisSize.min, children: values),
          )
        else
          ...values,
      ],
    );
  }
}

class _MetaCandidate {
  const _MetaCandidate(this.size, this.values);

  final String size;
  final List<_MetaValue> values;
}

Widget _metaValueWidget(_MetaValue value, TextStyle style) {
  final icon = value.icon;
  if (icon == null) {
    return Text(value.text, maxLines: 1, overflow: TextOverflow.ellipsis, style: style);
  }
  // The same style the line was measured with, so a value that was measured to
  // fit actually fits instead of overflowing by the difference between the two.
  return _TaskTransferSpeed(icon: icon, value: value.text, style: style);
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
  const _MetaSeparator({required this.color});

  final Color color;

  /// 8 px, the dot, and 8 px again.
  static const double width = 20;

  /// Space between the size and the first value.
  static const double gapBefore = 12;

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      width: width,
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
        const SizedBox(width: 2),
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
        final scaler = MediaQuery.textScalerOf(context);
        final direction = Directionality.of(context);
        // A Text merges its style with the default one; measure the merge, or
        // the shortened name comes out wider than the space it was cut for.
        final resolved = DefaultTextStyle.of(context).style.merge(style);
        double measure(String value) {
          return (TextPainter(
            text: TextSpan(text: value, style: resolved),
            maxLines: 1,
            textDirection: direction,
            textScaler: scaler,
          )..layout()).width;
        }

        if (measure(text) <= maxWidth) {
          return Text(text, maxLines: 1, softWrap: false, style: style);
        }
        return Text(_middleEllipsis(text, maxWidth, measure), maxLines: 1, softWrap: false, style: style);
      },
    );
  }
}

/// Shortens [text] to `head…extension` without cutting a surrogate pair.
String _middleEllipsis(String text, double maxWidth, double Function(String) measure) {
  final dot = text.lastIndexOf('.');
  final hasExtension = dot > 0 && dot < text.length - 1 && text.length - dot <= 12;
  final extension = hasExtension ? text.substring(dot) : '';
  final stem = hasExtension ? text.substring(0, dot) : text;
  final runes = stem.runes.toList(growable: false);
  if (runes.isEmpty) return '…$extension';
  var low = 0;
  var high = runes.length;
  while (low < high) {
    final mid = (low + high + 1) ~/ 2;
    final candidate = '${String.fromCharCodes(runes.take(mid))}…$extension';
    if (measure(candidate) <= maxWidth) {
      low = mid;
    } else {
      high = mid - 1;
    }
  }
  return '${String.fromCharCodes(runes.take(low))}…$extension';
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
