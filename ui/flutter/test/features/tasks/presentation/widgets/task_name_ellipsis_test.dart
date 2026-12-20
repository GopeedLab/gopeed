import 'package:flutter_test/flutter_test.dart';

import 'package:gopeed/features/tasks/presentation/widgets/task_card/task_name_ellipsis.dart';

/// A fake type scale: every rune is 10 px wide, the ellipsis included, so a
/// width can be reasoned about without a font.
double _measure(String text) => text.runes.length * 10.0;

String _shorten(String text, double maxWidth) => middleEllipsisName(text, maxWidth: maxWidth, measure: _measure);

/// A more realistic fake scale: CJK and the ellipsis are wide, ASCII is narrow.
double _wideMeasure(String text) {
  var width = 0.0;
  for (final rune in text.runes) {
    width += rune < 0x80 ? 8 : 14;
  }
  return width;
}

void main() {
  test('a name that fits is returned unchanged', () {
    const name = '城市漫步-上海第01集.mp4';
    expect(_shorten(name, _measure(name)), name);
    expect(_shorten(name, _measure(name) + 100), name);
  });

  test('two files that differ only in their episode keep telling them apart', () {
    const first = '城市漫步-上海第01集.mp4';
    const second = '城市漫步-上海第02集.mp4';
    // Narrower than either name, so both have to be shortened.
    final width = _measure(first) - 15;
    final a = _shorten(first, width);
    final b = _shorten(second, width);

    expect(a, isNot(b));
    expect(_measure(a), lessThanOrEqualTo(width));
    expect(_measure(b), lessThanOrEqualTo(width));
    // The start and the extension survive, and the tail still carries the
    // episode number that separates the two files.
    expect(a, startsWith('城市'));
    expect(a, endsWith('.mp4'));
    expect(a, contains('…'));
    expect(a, contains('1集'));
    expect(b, contains('2集'));
  });

  test('the maintainer example keeps the episode right before the extension', () {
    const name = '城市漫步-上海第01集.mp4';
    // Narrower than the full name (168 with this scale), so a head, the
    // ellipsis, `第01集` and `.mp4` have to fit in less.
    const width = 160.0;
    final shortened = middleEllipsisName(name, maxWidth: width, measure: _wideMeasure);
    expect(shortened, startsWith('城市漫'));
    expect(shortened, contains('…'));
    // The whole episode marker survives, which a trailing ellipsis would lose.
    expect(shortened, endsWith('第01集.mp4'));
    expect(_wideMeasure(shortened), lessThanOrEqualTo(width));
  });

  test('a name without an extension keeps its head and its tail', () {
    const group = '城市漫步-上海第01集';
    final shortened = _shorten(group, _measure(group) - 20);
    expect(shortened, startsWith('城市'));
    expect(shortened, endsWith('1集'));
    expect(shortened, contains('…'));
    expect(_measure(shortened), lessThanOrEqualTo(_measure(group) - 20));
  });

  test('a tail in the middle of a surrogate pair is not cut in half', () {
    const name = '🎬城市漫步-上海第01集🎞️.mp4';
    for (var width = 20.0; width < _measure(name); width += 10) {
      final shortened = _shorten(name, width);
      // No lone surrogate anywhere: every code unit that starts a pair is
      // followed by its second half.
      final units = shortened.codeUnits;
      var i = 0;
      while (i < units.length) {
        final unit = units[i];
        if (unit >= 0xD800 && unit <= 0xDBFF) {
          // A high surrogate must be followed by its low half; the low half is
          // then consumed so it is not mistaken for an orphan.
          expect(i + 1, lessThan(units.length), reason: 'lone high surrogate in "$shortened"');
          expect(units[i + 1], inInclusiveRange(0xDC00, 0xDFFF), reason: 'lone high surrogate in "$shortened"');
          i += 2;
          continue;
        }
        expect(unit, isNot(inInclusiveRange(0xDC00, 0xDFFF)), reason: 'lone low surrogate in "$shortened"');
        i++;
      }
    }
  });

  test('a name too narrow for a head still keeps the extension', () {
    const name = '城市漫步-上海第01集.mp4';
    for (var width = 0.0; width < 100; width += 10) {
      expect(_shorten(name, width), endsWith('.mp4'));
    }
  });
}
