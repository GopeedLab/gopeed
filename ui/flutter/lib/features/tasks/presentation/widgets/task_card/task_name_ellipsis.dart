/// Shortens a task name by replacing its middle with an ellipsis.
///
/// A task list is scanned by the file name, and two files often differ only in
/// their tail: an episode number, a part number, a release tag. A trailing
/// ellipsis throws exactly that away, and keeping only the last segment loses
/// the beginning. So a shortened name keeps its head, an ellipsis, and a tail
/// that still contains what comes just before the extension.
///
/// The tail is the last `-`/`_`/space separated segment, or the last digit run
/// with what follows it, because that is where an episode or part number sits.
/// When neither fits next to a head, the kept characters are split between the
/// head and the tail instead.
///
/// [measure] is the width of a candidate string in the style the name will be
/// painted with. A name that already fits is returned unchanged.
String middleEllipsisName(String text, {required double maxWidth, required double Function(String text) measure}) {
  if (measure(text) <= maxWidth) return text;

  // A short last dot-segment is an extension: it is kept whole and does not
  // take part in the head/tail split.
  final dot = text.lastIndexOf('.');
  final hasExtension = dot > 0 && dot < text.length - 1 && text.length - dot <= 12;
  final extension = hasExtension ? text.substring(dot) : '';
  final stem = hasExtension ? text.substring(0, dot) : text;
  final runes = stem.runes.toList(growable: false);
  if (runes.isEmpty) return '…$extension';

  String headOf(int length) => String.fromCharCodes(runes.take(length));

  /// The longest head that fits next to [tail], or 0 if not even one rune does.
  int headFor(String tail) {
    final tailLength = tail.runes.length;
    final maxHead = runes.length - tailLength;
    if (maxHead < 1) return 0;
    bool fits(int headLength) => measure('${headOf(headLength)}…$tail$extension') <= maxWidth;
    if (!fits(1)) return 0;
    var low = 1;
    var high = maxHead;
    while (low < high) {
      final mid = (low + high + 1) ~/ 2;
      if (fits(mid)) {
        low = mid;
      } else {
        high = mid - 1;
      }
    }
    return low;
  }

  // Prefer a tail that ends at a natural boundary, so the episode or part
  // number survives; fall back to splitting the characters evenly.
  for (final tail in _preferredTails(runes)) {
    final head = headFor(tail);
    if (head > 0) return '${headOf(head)}…$tail$extension';
  }

  String split(int keep) {
    // Roughly 60/40 between the head and the tail: the head identifies the
    // file, the tail still carries the last characters of the name.
    final head = (keep * 3 / 5).ceil();
    final tail = keep - head;
    return '${headOf(head)}'
        '…'
        '${String.fromCharCodes(runes.skip(runes.length - tail))}'
        '$extension';
  }

  // The candidate grows monotonically with `keep`, so the widest one that fits
  // can be binary searched. `keep` never reaches the whole stem: this candidate
  // is the full stem plus an ellipsis, which is wider than the name that did
  // not fit.
  var low = 0;
  var high = runes.length;
  while (low < high) {
    final mid = (low + high + 1) ~/ 2;
    if (measure(split(mid)) <= maxWidth) {
      low = mid;
    } else {
      high = mid - 1;
    }
  }
  if (low == 0) return '…$extension';
  return split(low);
}

/// Suffixes of [runes] that begin where a file name usually changes: after the
/// last separator, and at the last digit run. Empty when neither is useful.
Iterable<String> _preferredTails(List<int> runes) sync* {
  const separators = {'-', '_', ' ', '.', '·', '、', ',', '/', r'\', '(', ')', '（', '）', '[', ']', '【', '】'};
  for (var i = runes.length - 1; i >= 0; i--) {
    if (separators.contains(String.fromCharCode(runes[i]))) {
      if (i + 1 < runes.length) yield String.fromCharCodes(runes.sublist(i + 1));
      break;
    }
  }
  bool isDigit(int rune) => rune >= 0x30 && rune <= 0x39;
  var start = -1;
  for (var i = runes.length - 1; i >= 0; i--) {
    if (isDigit(runes[i])) {
      start = i;
    } else if (start >= 0) {
      break;
    }
  }
  if (start > 0) yield String.fromCharCodes(runes.sublist(start));
}
