import 'dart:math' as math;

import 'package:flutter/widgets.dart';

import 'app_tooltip.dart';
import 'file_tree_horizontal_viewport.dart';
import 'middle_ellipsis_text.dart';

/// At rest keep both ends of a file name. Dragging reveals the original text.
class FileTreeName extends StatelessWidget {
  const FileTreeName({
    super.key,
    required this.name,
    required this.style,
    required this.middleEllipsis,
    required this.controller,
    required this.contentWidth,
    this.treeContentOffset,
  });

  final String name;
  final bool middleEllipsis;
  final TextStyle style;
  final ScrollController controller;
  final double contentWidth;

  /// The name's leading position on the canvas when the whole tree scrolls.
  /// Null means that only the name scrolls, with the trailing columns frozen.
  final double? treeContentOffset;

  @override
  Widget build(BuildContext context) {
    final treeViewportWidth = FileTreeHorizontalViewport.widthOf(context);
    final direction = Directionality.of(context);
    return AppTooltip(
      message: name,
      child: LayoutBuilder(
        builder: (context, constraints) => AnimatedBuilder(
          animation: controller,
          builder: (context, child) {
            final offset = controller.hasClients ? controller.offset : 0.0;
            final available = treeContentOffset == null
                ? constraints.maxWidth + offset
                : (treeViewportWidth ?? constraints.maxWidth) + offset - treeContentOffset!;
            final width = math.max(
              0.0,
              math.min(treeContentOffset == null ? contentWidth : constraints.maxWidth, available),
            );
            final text = SizedBox(
              width: width,
              child: middleEllipsis && offset <= 0
                  ? MiddleEllipsisText(text: name, style: style)
                  : Text(name, style: style, maxLines: 1, softWrap: false, overflow: TextOverflow.ellipsis),
            );
            if (treeContentOffset != null) {
              return Align(alignment: AlignmentDirectional.centerStart, child: text);
            }
            return ClipRect(
              child: OverflowBox(
                alignment: AlignmentDirectional.centerStart,
                minWidth: 0,
                maxWidth: double.infinity,
                child: Transform.translate(
                  offset: Offset(direction == TextDirection.rtl ? offset : -offset, 0),
                  child: text,
                ),
              ),
            );
          },
        ),
      ),
    );
  }
}
