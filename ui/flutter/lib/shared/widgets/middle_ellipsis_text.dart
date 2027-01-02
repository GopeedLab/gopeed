import 'package:flutter/widgets.dart';

import 'single_line_text_measure.dart';
import 'task_name_ellipsis.dart';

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
