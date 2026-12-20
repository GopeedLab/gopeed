import 'package:flutter_test/flutter_test.dart';

import 'package:gopeed/features/tasks/presentation/widgets/task_card/task_meta_plan.dart';

/// A fake type scale: every character is 10 px wide and a speed arrow 12 px, so
/// a width can be reasoned about without a font.
double _text(String value) => value.length * 10.0;

double _value(TaskMetaValue value) => (value.icon == null ? 0.0 : 12.0) + _text(value.text);

const _downloading = TaskMetaFields(
  size: '20.05 MB / 37.37 MB',
  sizeCompact: '54%',
  speed: '490.24 KB/s',
  uploadSpeed: '1.23 MB/s',
  status: '37 秒',
);

const _seeding = TaskMetaFields(
  size: '20.05 MB / 37.37 MB',
  sizeCompact: '54%',
  speed: '12.34 MB/s',
  uploadSpeed: '1.23 MB/s',
  status: '做种中',
  seeding: true,
);

const _paused = TaskMetaFields(size: '410 MB / 630 MB', sizeCompact: '65%', status: '已暂停');

TaskMetaPlan _plan(TaskMetaFields fields, double maxWidth) => planTaskMeta(
  fields,
  maxWidth: maxWidth,
  measureText: _text,
  measureValue: _value,
);

/// The width the selector needs for an exact combination of fields.
double _widthOf({required String? size, required List<TaskMetaValue> values}) {
  var width = size == null ? 0.0 : _text(size);
  for (final (index, value) in values.indexed) {
    width += index == 0 ? (size == null ? 0.0 : taskMetaGroupGap) : taskMetaSeparatorWidth;
    width += _value(value);
  }
  return width;
}

List<String> _texts(TaskMetaPlan plan) => plan.values.map((value) => value.text).toList(growable: false);

void main() {
  test('a download gives up the upload speed, then the bytes, then the time', () {
    final full = _plan(_downloading, 10000);
    expect(_texts(full), ['490.24 KB/s', '1.23 MB/s', '37 秒']);
    final speed = full.values[0];
    final upload = full.values[1];
    final status = full.values[2];

    final stages = [
      _widthOf(size: '20.05 MB / 37.37 MB', values: [speed, upload, status]),
      _widthOf(size: '20.05 MB / 37.37 MB', values: [speed, status]),
      _widthOf(size: '54%', values: [speed, status]),
      _widthOf(size: '54%', values: [speed]),
      _widthOf(size: null, values: [speed]),
    ];

    // At its own width the full line still fits.
    expect(_texts(_plan(_downloading, stages[0])), ['490.24 KB/s', '1.23 MB/s', '37 秒']);
    expect(_plan(_downloading, stages[0]).size, '20.05 MB / 37.37 MB');

    // One pixel below the full line: the upload speed is what goes first.
    final step1 = _plan(_downloading, stages[0] - 1);
    expect(_texts(step1), ['490.24 KB/s', '37 秒']);
    expect(step1.size, '20.05 MB / 37.37 MB');

    // The bytes become a percentage without bringing the upload speed back.
    final step2 = _plan(_downloading, stages[1] - 1);
    expect(_texts(step2), ['490.24 KB/s', '37 秒']);
    expect(step2.size, '54%');

    // Then the remaining time goes.
    final step3 = _plan(_downloading, stages[2] - 1);
    expect(_texts(step3), ['490.24 KB/s']);
    expect(step3.size, '54%');

    // The byte count is the last value to go, not the speed.
    final step4 = _plan(_downloading, stages[3] - 1);
    expect(step4.size, isNull);
    expect(_texts(step4), ['490.24 KB/s']);
    expect(step4.overflow, isFalse);
  });

  test('seeding keeps the upload speed and drops the download speed first', () {
    final full = _plan(_seeding, 10000);
    expect(_texts(full).first, '1.23 MB/s');
    final fullWidth = _widthOf(size: '20.05 MB / 37.37 MB', values: full.values);
    final reduced = _plan(_seeding, fullWidth - 1);
    expect(_texts(reduced), ['1.23 MB/s', '做种中']);
    expect(reduced.size, '20.05 MB / 37.37 MB');
  });

  test('a paused task drops its state last and never returns an empty line', () {
    final full = _plan(_paused, 10000);
    expect(_texts(full), ['已暂停']);
    expect(full.size, '410 MB / 630 MB');

    final narrow = _plan(_paused, 0);
    expect(_texts(narrow), isEmpty);
    // The byte count stays, so a paused card is never blank.
    expect(narrow.size, '65%');
    expect(narrow.overflow, isTrue);
  });

  test('narrowing the line never brings a hidden value back', () {
    var seen = _texts(_plan(_downloading, 900)).toSet();
    var lastSize = _plan(_downloading, 900).size;
    var bytesSeen = false;
    var percentSeen = false;
    for (var width = 895.0; width >= 10; width -= 5) {
      final plan = _plan(_downloading, width);
      final shown = _texts(plan).toSet();
      // Nothing may appear as the line gets narrower.
      expect(shown.difference(seen), isEmpty, reason: 'at ${width}px: $plan');
      seen = shown;
      final hasBytes = plan.size == '20.05 MB / 37.37 MB';
      final hasPercent = plan.size == '54%';
      // The exact bytes and the percentage never swap back either.
      expect(hasBytes && percentSeen, isFalse, reason: 'the bytes came back at ${width}px');
      if (hasBytes) bytesSeen = true;
      if (hasPercent) percentSeen = true;
      if (hasBytes || hasPercent) lastSize = plan.size;
    }
    expect(bytesSeen, isTrue);
    expect(percentSeen, isTrue);
    expect(lastSize, '54%');
  });
}
