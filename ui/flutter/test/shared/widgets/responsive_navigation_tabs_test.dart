import 'package:flutter_test/flutter_test.dart';

import 'package:gopeed/shared/widgets/responsive_navigation_layout.dart';

/// Every character is 10 px, so widths are easy to reason about.
double _measure(String label) => label.length * 10.0;

const _failed = (label: 'Failed', count: 0);
const _completed = (label: 'Completed', count: 0);
const _downloading = (label: 'Downloading', count: 3);

void main() {
  test('the padding is narrowed before a zero count is dropped', () {
    // Labels only: 60 + 90 = 150; with a " 0" each: 190.
    final items = [_failed, _completed];
    final wide = planMobileTabs(items: items, maxWidth: 400, measureText: _measure);
    expect(wide.horizontalPadding, 16);
    expect(wide.showZeroCounts, isTrue);

    final narrow = planMobileTabs(items: items, maxWidth: 240, measureText: _measure);
    // 16 px padding on each side no longer fits, 12 does, so the counts stay.
    expect(narrow.horizontalPadding, 12);
    expect(narrow.showZeroCounts, isTrue);

    final narrower = planMobileTabs(items: items, maxWidth: 200, measureText: _measure);
    // Only now, with the smallest useful padding, do the zeros go.
    expect(narrower.horizontalPadding, 12);
    expect(narrower.showZeroCounts, isFalse);
  });

  test('a count, zero or not, stays while the row has room for it', () {
    final live = planMobileTabs(items: [_downloading], maxWidth: 200, measureText: _measure);
    expect(live.showZeroCounts, isTrue);
    expect(live.horizontalPadding, 16);
    final zero = planMobileTabs(items: [_failed], maxWidth: 200, measureText: _measure);
    expect(zero.showZeroCounts, isTrue);
  });

  test('a row that cannot fit at all falls back to the smallest padding', () {
    final plan = planMobileTabs(items: [_downloading], maxWidth: 40, measureText: _measure);
    expect(plan.horizontalPadding, 4);
    expect(plan.showZeroCounts, isFalse);
  });
}
