import 'package:flutter/widgets.dart';

/// Measures single-line text with one [TextPainter], reused for every string a
/// single layout has to size, and disposed with [dispose].
///
/// A line that tries several candidates measures some of the same strings more
/// than once; a painter created per candidate was never disposed, and the same
/// text was laid out again and again. Callers create one of these per layout,
/// keep it for the duration of the measurement, and dispose it in a `finally`.
class SingleLineTextMeasure {
  SingleLineTextMeasure({
    required TextStyle style,
    required TextScaler textScaler,
    required TextDirection textDirection,
  }) : _style = style {
    _painter = TextPainter(
      text: TextSpan(text: '', style: style),
      maxLines: 1,
      textScaler: textScaler,
      textDirection: textDirection,
    );
  }

  final TextStyle _style;
  final Map<String, double> _widths = {};
  late final TextPainter _painter;
  bool _disposed = false;

  /// Width of [value] painted with the style this measurer was built for.
  double text(String value) {
    assert(!_disposed, 'a measurer cannot be used after dispose()');
    final cached = _widths[value];
    if (cached != null) return cached;
    final painter = _painter
      ..text = TextSpan(text: value, style: _style)
      ..layout();
    final width = painter.width;
    _widths[value] = width;
    return width;
  }

  /// Releases the painter. Called once per layout, after the last measurement.
  void dispose() {
    if (_disposed) return;
    _disposed = true;
    _painter.dispose();
  }
}
