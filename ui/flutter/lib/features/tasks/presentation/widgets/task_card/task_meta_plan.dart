import 'package:flutter/foundation.dart' show immutable, listEquals;
import 'package:flutter/material.dart' show Icons;
import 'package:flutter/widgets.dart' show IconData;

/// Space between the transferred bytes, which start the line, and the group on
/// the right; the smallest gap the two groups may have.
const double taskMetaGroupGap = 12;

/// Width of a dot separator between two values on the right.
const double taskMetaSeparatorWidth = 20;

/// One value on the meta line under a task name: a speed with its arrow, the
/// remaining time, or the state of a paused task.
@immutable
class TaskMetaValue {
  const TaskMetaValue({this.icon, required this.text});

  /// Null for a plain text value, e.g. the status.
  final IconData? icon;
  final String text;

  @override
  bool operator ==(Object other) =>
      other is TaskMetaValue && other.icon == icon && other.text == text;

  @override
  int get hashCode => Object.hash(icon, text);

  @override
  String toString() => 'TaskMetaValue($text)';
}

/// Everything a task card can put on its meta line, before anything is dropped.
@immutable
class TaskMetaFields {
  const TaskMetaFields({
    required this.size,
    this.sizeCompact,
    this.speed,
    this.uploadSpeed,
    this.status,
    this.seeding = false,
  });

  /// Transferred bytes, e.g. `20.05 MB / 37.37 MB`.
  final String size;

  /// Short form of [size], e.g. `54%`.
  final String? sizeCompact;
  final String? speed;
  final String? uploadSpeed;
  final String? status;

  /// Whether the upload speed outranks the download speed.
  final bool seeding;
}

/// The values a card actually paints: [size] starts the line, [values] sit as a
/// group at its end.
@immutable
class TaskMetaPlan {
  const TaskMetaPlan({this.size, this.values = const [], this.overflow = false});

  final String? size;
  final List<TaskMetaValue> values;

  /// True when even this reduced plan is wider than the card, so the widgets
  /// have to shrink instead of painting outside it.
  final bool overflow;

  @override
  String toString() => 'TaskMetaPlan(size: $size, values: $values, overflow: $overflow)';
}

/// Picks what a meta line shows at [maxWidth].
///
/// The line never wraps, so a line that does not fit has to give values up. The
/// order is fixed and it always removes from the same set:
///
///  1. the secondary speed (the upload speed while downloading, the download
///     speed while seeding);
///  2. the transferred bytes become a percentage;
///  3. the remaining time (or the state of a paused task);
///  4. the byte count itself, because the download speed is the last value a
///     user scanning the list wants to lose.
///
/// Because the candidates are built by removing one field at a time, a narrower
/// window can never show more than a wider one: a hidden secondary speed does
/// not come back when the bytes turn into a percentage.
TaskMetaPlan planTaskMeta(
  TaskMetaFields fields, {
  required double maxWidth,
  required double Function(String text) measureText,
  required double Function(TaskMetaValue value) measureValue,
}) {
  final primaryText = fields.seeding ? fields.uploadSpeed : fields.speed;
  final secondaryText = fields.seeding ? fields.speed : fields.uploadSpeed;
  final primary = primaryText == null
      ? null
      : TaskMetaValue(icon: fields.seeding ? Icons.north : Icons.south, text: primaryText);
  final secondary = secondaryText == null
      ? null
      : TaskMetaValue(icon: fields.seeding ? Icons.south : Icons.north, text: secondaryText);
  final status = fields.status == null ? null : TaskMetaValue(text: fields.status!);
  final compact = fields.sizeCompact != null && fields.sizeCompact != fields.size ? fields.sizeCompact : null;

  final plans = <TaskMetaPlan>[
    TaskMetaPlan(size: fields.size, values: [primary, secondary, status].nonNulls.toList(growable: false)),
  ];
  TaskMetaPlan current = plans.single;
  void reduce(TaskMetaPlan next) {
    if (next.size == current.size && listEquals(next.values, current.values)) return;
    if (next.size == null && next.values.isEmpty) return;
    current = next;
    plans.add(next);
  }

  // 1. The secondary speed goes first.
  reduce(TaskMetaPlan(size: current.size, values: [primary, status].nonNulls.toList(growable: false)));
  // 2. The exact bytes become a percentage.
  if (compact != null) reduce(TaskMetaPlan(size: compact, values: current.values));
  // 3. The remaining time or the paused state goes.
  reduce(TaskMetaPlan(size: current.size, values: [primary].nonNulls.toList(growable: false)));
  // 4. The byte count goes too; the read/write speed stays to the end.
  reduce(TaskMetaPlan(values: current.values));

  double width(TaskMetaPlan plan) {
    var total = plan.size == null ? 0.0 : measureText(plan.size!);
    for (final (index, value) in plan.values.indexed) {
      total += index == 0
          ? (plan.size == null ? 0.0 : taskMetaGroupGap)
          : taskMetaSeparatorWidth;
      total += measureValue(value);
    }
    return total;
  }

  for (final plan in plans) {
    if (width(plan) <= maxWidth) return plan;
  }
  return TaskMetaPlan(size: plans.last.size, values: plans.last.values, overflow: true);
}
