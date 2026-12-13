/// Shortens a task name by replacing its middle with an ellipsis.
///
/// A task list is scanned by the file name, and two files often differ only in
/// their tail: an episode number, a part number, a release tag. A trailing
/// ellipsis throws exactly that away, and keeping only the last segment loses
/// the beginning. So a shortened name keeps its head, an ellipsis, and a tail
/// that still contains what comes just before the extension.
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

  String candidate(int keep) {
    // Roughly 60/40 between the head and the tail: the head identifies the
    // file, the tail has to be long enough to still contain the episode number
    // or part number that tells two similar names apart.
    final head = (keep * 3 / 5).ceil();
    final tail = keep - head;
    return '${String.fromCharCodes(runes.take(head))}'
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
    if (measure(candidate(mid)) <= maxWidth) {
      low = mid;
    } else {
      high = mid - 1;
    }
  }
  if (low == 0) return '…$extension';
  return candidate(low);
}
