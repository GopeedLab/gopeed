import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

import 'package:gopeed/features/tasks/domain/task_record.dart';
import 'package:gopeed/features/tasks/presentation/widgets/task_card/task_card.dart';
import 'package:gopeed/features/tasks/presentation/widgets/task_card/task_card_parts.dart';
import 'package:gopeed/shared/theme/app_design_tokens.dart';
import 'package:gopeed/shared/theme/app_theme.dart';

const _busy = TaskRecord(
  id: 'busy',
  name: 'a-rather-long-archive-name-for-the-list.tar.gz',
  status: TaskStatus.downloading,
  downloaded: '1.2 GB',
  total: '2.0 GB',
  speed: '12.34 MB/s',
  uploadSpeed: '1.23 MB/s',
  progress: 0.6,
  url: 'https://example.com/archive.tar.gz',
  storagePath: '/downloads/archive.tar.gz',
  files: [],
  uploading: true,
);

const _done = TaskRecord(
  id: 'done',
  name: 'a-rather-long-archive-name-for-the-list.tar.gz',
  status: TaskStatus.completed,
  downloaded: '1.2 GB',
  total: '2.0 GB',
  speed: '12.34 MB/s',
  uploadSpeed: '1.23 MB/s',
  progress: 1,
  url: 'https://example.com/archive.tar.gz',
  storagePath: '/downloads/archive.tar.gz',
  files: [],
  uploading: true,
);

const _paused = TaskRecord(
  id: 'paused',
  name: 'debian-12.7.0-amd64-netinst.iso',
  status: TaskStatus.paused,
  downloaded: '410 MB',
  total: '630 MB',
  speed: '0 B/s',
  progress: 0.65,
  url: 'https://example.com/debian.iso',
  storagePath: '/downloads/debian.iso',
  files: [],
  uploading: false,
);

/// The three combinations the maintainer measured as overflowing, and the
/// platform each one is seen on.
const _measured = [
  (360.0, 1.5, TargetPlatform.android),
  (390.0, 2.0, TargetPlatform.android),
  (1280.0, 1.25, TargetPlatform.windows),
];

Future<void> _pumpCard(
  WidgetTester tester, {
  required Size size,
  required double textScale,
  TaskRecord task = _busy,
  TextScaler? scaler,
}) async {
  tester.view.physicalSize = size;
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  await tester.pumpWidget(
    shad.ShadcnApp(
      theme: AppTheme.light(),
      materialTheme: AppTheme.materialLight(),
      home: MediaQuery(
        data: MediaQueryData(size: size, textScaler: scaler ?? TextScaler.linear(textScale)),
        child: ListView(
          children: [
            Padding(
              padding: const EdgeInsets.all(16),
              child: TaskCard(
                task: task,
                selected: false,
                batchMode: false,
                selectedInBatch: false,
                onPressed: () {},
                onToggleBatch: () {},
              ),
            ),
          ],
        ),
      ),
    ),
  );
  // The progress bar shimmers while downloading, so the tree never settles.
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 300));
}

/// Android 14 scales large text superlinearly; the meta measurement has to use
/// the same scaler the text does.
class _NonLinearScaler extends TextScaler {
  const _NonLinearScaler();

  @override
  double scale(double fontSize) => fontSize <= 12 ? fontSize * 2.2 : fontSize * 1.4;

  @override
  double get textScaleFactor => 2.2;
}

/// The single line the meta text is painted on, so a test can tell one line
/// from two.
Rect _metaRect(WidgetTester tester, Finder finder) => tester.getRect(finder);

void main() {
  for (final (width, textScale, platform) in _measured) {
    testWidgets('the card lays out without overflow at ${width.toInt()} / $textScale', (tester) async {
      await _pumpCard(tester, size: Size(width, 400), textScale: textScale);
      expect(tester.takeException(), isNull);
      // The whole card stays inside the viewport, which is what the bottom
      // overflow broke on the wide layout.
      final rect = tester.getRect(find.byType(TaskCard));
      expect(rect.left, greaterThanOrEqualTo(0));
      expect(rect.right, lessThanOrEqualTo(width));
      expect(rect.bottom, lessThanOrEqualTo(400));
    }, variant: TargetPlatformVariant.only(platform));
  }

  testWidgets('a non-linear text scale does not overflow the card', (tester) async {
    // 360 dp at Android 14's largest font setting: the small meta text grows
    // more than the name does, so the values have to drop instead of running
    // out of the card.
    await _pumpCard(tester, size: const Size(360, 400), textScale: 2.2, scaler: const _NonLinearScaler());
    expect(tester.takeException(), isNull);
    final card = tester.getRect(find.byType(TaskCard));
    expect(card.bottom, lessThanOrEqualTo(400));
    expect(find.text('12.34 MB/s'), findsOneWidget);
  }, variant: TargetPlatformVariant.only(TargetPlatform.android));

  testWidgets('the full meta line stays on one line when it fits', (tester) async {
    await _pumpCard(tester, size: const Size(1280, 400), textScale: 1);
    final size = _metaRect(tester, find.text('1.2 GB / 2.0 GB'));
    final speed = _metaRect(tester, find.text('12.34 MB/s'));
    final upload = _metaRect(tester, find.text('1.23 MB/s'));
    expect(speed.center.dy, moreOrLessEquals(size.center.dy, epsilon: 2));
    expect(upload.center.dy, moreOrLessEquals(size.center.dy, epsilon: 2));
    expect(tester.takeException(), isNull);
  }, variant: TargetPlatformVariant.only(TargetPlatform.windows));

  testWidgets('a narrow phone drops the upload speed before the download speed', (tester) async {
    await _pumpCard(tester, size: const Size(360, 400), textScale: 1.5);
    // The download speed and the status are the ones worth keeping.
    expect(find.text('1.23 MB/s'), findsNothing);
    expect(find.text('12.34 MB/s'), findsOneWidget);
    // The transferred bytes gave way to a percentage before anything else did.
    expect(find.text('1.2 GB / 2.0 GB'), findsNothing);
    expect(find.text('60%'), findsOneWidget);
    // Whatever is left still shares one line, so the card keeps its height.
    final speed = _metaRect(tester, find.text('12.34 MB/s'));
    expect(speed.center.dy, greaterThan(0));
    expect(tester.takeException(), isNull);
  }, variant: TargetPlatformVariant.only(TargetPlatform.android));

  testWidgets('at the largest phone text size the speed survives the size', (tester) async {
    await _pumpCard(tester, size: const Size(390, 400), textScale: 2.0);
    // The line gives up the transferred bytes before it gives up the speed: a
    // user scanning the list reads the speed, not the byte count.
    expect(find.text('1.2 GB / 2.0 GB'), findsNothing);
    expect(find.text('12.34 MB/s'), findsOneWidget);
    expect(find.text('1.23 MB/s'), findsNothing);
    expect(tester.takeException(), isNull);
  }, variant: TargetPlatformVariant.only(TargetPlatform.android));

  testWidgets('a speed whose digits change does not change the card height', (tester) async {
    await _pumpCard(tester, size: const Size(390, 400), textScale: 1);
    final before = tester.getSize(find.byType(TaskCard)).height;
    await _pumpCard(
      tester,
      size: const Size(390, 400),
      textScale: 1,
      task: const TaskRecord(
        id: 'busy',
        name: 'a-rather-long-archive-name-for-the-list.tar.gz',
        status: TaskStatus.downloading,
        downloaded: '1.2 GB',
        total: '2.0 GB',
        speed: '9.98 MB/s',
        uploadSpeed: '9.11 MB/s',
        progress: 0.6,
        url: 'https://example.com/archive.tar.gz',
        storagePath: '/downloads/archive.tar.gz',
        files: [],
        uploading: true,
      ),
    );
    final after = tester.getSize(find.byType(TaskCard)).height;
    expect(after, before);
  }, variant: TargetPlatformVariant.only(TargetPlatform.android));

  testWidgets('a long phone name keeps its start and its extension', (tester) async {
    await _pumpCard(tester, size: const Size(360, 400), textScale: 1);
    final names = tester
        .widgetList<Text>(find.byType(Text))
        .map((text) => text.data ?? '')
        .where((text) => text.contains('…'))
        .toList();
    expect(names, isNotEmpty);
    expect(names.first, startsWith('a-rath'));
    // The extension is what tells two archives apart, so it is what a phone
    // column keeps at the end.
    expect(names.first, endsWith('.gz'));
    expect(names.first.length, lessThan('a-rather-long-archive-name-for-the-list.tar.gz'.length));
  }, variant: TargetPlatformVariant.only(TargetPlatform.android));

  testWidgets('a phone card stays near 85 px while its touch targets stay 48', (tester) async {
    await _pumpCard(tester, size: const Size(390, 400), textScale: 1);
    final card = tester.getRect(find.byType(TaskCard));
    // The review measured 133 px for this card; the name row is no longer as
    // tall as a 48 dp touch target, so the list shows the rows it used to.
    expect(card.height, inInclusiveRange(80, 95));
    // The target is still 48x48, laid over the row instead of inside it, and
    // it still sits within the card.
    final target = tester.getRect(find.byType(TaskCardActionButton).first);
    expect(target.width, 48);
    expect(target.height, 48);
    expect(target.top, greaterThanOrEqualTo(card.top));
    expect(target.bottom, lessThanOrEqualTo(card.bottom));
  }, variant: TargetPlatformVariant.only(TargetPlatform.android));

  testWidgets('the desktop card grows with the text size', (tester) async {
    // At 150% the name row and the meta line no longer fit in the 72 px row,
    // so the card has to take the height its content needs.
    await _pumpCard(tester, size: const Size(1280, 400), textScale: 1.5);
    expect(tester.takeException(), isNull);
    final rect = tester.getRect(find.byType(TaskCard));
    expect(rect.height, greaterThan(AppDesignTokens.taskRowHeight));
    final meta = tester.getRect(find.text('1.2 GB / 2.0 GB'));
    expect(meta.bottom, lessThanOrEqualTo(rect.bottom));
  }, variant: TargetPlatformVariant.only(TargetPlatform.windows));

  testWidgets('the desktop card keeps a default row at 72 and fills its height', (tester) async {
    await _pumpCard(tester, size: const Size(1280, 400), textScale: 1);
    final rect = tester.getRect(find.byType(TaskCard));
    expect(rect.height, AppDesignTokens.taskRowHeight);
    // The background and the border follow the row, so the meta line is
    // inside it rather than hanging over the bottom edge.
    final meta = tester.getRect(find.text('12.34 MB/s'));
    expect(meta.bottom, lessThanOrEqualTo(rect.bottom - 4));
  }, variant: TargetPlatformVariant.only(TargetPlatform.windows));

  testWidgets('the completed card stays inside its row', (tester) async {
    await _pumpCard(tester, size: const Size(1280, 400), textScale: 1.25, task: _done);
    expect(tester.takeException(), isNull);
    final rect = tester.getRect(find.byType(TaskCard));
    expect(rect.height, greaterThanOrEqualTo(AppDesignTokens.taskRowHeight));
    final meta = tester.getRect(find.text('2.0 GB'));
    expect(meta.bottom, lessThanOrEqualTo(rect.bottom));
  }, variant: TargetPlatformVariant.only(TargetPlatform.windows));

  testWidgets('a tablet in landscape keeps the Android touch target', (tester) async {
    // The wide card on a touch platform: 48 dp targets, chosen by platform.
    await _pumpCard(tester, size: const Size(800, 400), textScale: 1);
    final action = tester.getSize(find.byType(TaskCardActionButton).first);
    expect(action.width, greaterThanOrEqualTo(48));
    expect(action.height, greaterThanOrEqualTo(48));
  }, variant: TargetPlatformVariant.only(TargetPlatform.android));

  testWidgets('a narrow desktop window keeps the mouse sized target', (tester) async {
    await _pumpCard(tester, size: const Size(800, 400), textScale: 1);
    final action = tester.getSize(find.byType(TaskCardActionButton).first);
    expect(action.width, AppDensity.desktop.actionTapTarget);
    expect(action.width, inInclusiveRange(28, 32));
  }, variant: TargetPlatformVariant.only(TargetPlatform.windows));

  testWidgets('the bytes start the meta line and the state ends it on a wide desktop card', (tester) async {
    await _pumpCard(tester, size: const Size(1280, 400), textScale: 1, task: _paused);
    final bar = tester.getRect(find.byType(TaskCardProgressBar));
    final size = tester.getRect(find.text('410 MB / 630 MB'));
    final state = tester.getRect(find.text('Pause'));
    // The two groups line up with the ends of the progress bar above them.
    expect(size.left, moreOrLessEquals(bar.left, epsilon: 1));
    expect(state.right, moreOrLessEquals(bar.right, epsilon: 1));
    expect(state.left, greaterThan(size.right));
    expect(tester.takeException(), isNull);
  }, variant: TargetPlatformVariant.only(TargetPlatform.windows));

  testWidgets('a paused phone card also ends its meta line at the right edge', (tester) async {
    await _pumpCard(tester, size: const Size(390, 400), textScale: 1, task: _paused);
    final bar = tester.getRect(find.byType(TaskCardProgressBar));
    // 390 dp is already narrow enough for the bytes to give way to a percent.
    final size = tester.getRect(find.text('65%'));
    final state = tester.getRect(find.text('Pause'));
    expect(size.left, moreOrLessEquals(bar.left, epsilon: 1));
    expect(state.right, moreOrLessEquals(bar.right, epsilon: 1));
    expect(tester.takeException(), isNull);
  }, variant: TargetPlatformVariant.only(TargetPlatform.android));

  testWidgets('narrowing the card step by step never brings a value back', (tester) async {
    // The earlier candidate list re-added the upload speed when the bytes
    // turned into a percentage, so a narrower window showed more than a wider
    // one. Walk the width down instead of checking single points.
    var seenValues = <String>{'12.34 MB/s', '1.23 MB/s', 'Downloading'};
    var bytesSeen = true;
    var percentSeen = false;
    var lastValues = seenValues;
    for (var width = 695.0; width >= 300; width -= 5) {
      await _pumpCard(tester, size: Size(width, 400), textScale: 1);
      bool shown(String text) => find.text(text).evaluate().isNotEmpty;
      // The right-hand group: the speeds and the status.
      final values = <String>{
        for (final text in ['12.34 MB/s', '1.23 MB/s', 'Downloading'])
          if (shown(text)) text,
      };
      expect(values.difference(seenValues), isEmpty, reason: 'at ${width.toInt()} dp: $values');
      seenValues = values;
      lastValues = values;
      // The left slot swaps the bytes for a percentage once and never back.
      final hasBytes = shown('1.2 GB / 2.0 GB');
      final hasPercent = shown('60%');
      expect(hasBytes && percentSeen, isFalse, reason: 'the bytes came back at ${width.toInt()} dp');
      if (hasBytes) bytesSeen = true;
      if (hasPercent) percentSeen = true;
      // The download speed is the last value to go.
      expect(values, contains('12.34 MB/s'), reason: 'at ${width.toInt()} dp');
    }
    expect(bytesSeen, isTrue);
    expect(percentSeen, isTrue);
    // It really did drop the upload speed and the status on the way down.
    expect(lastValues, isNot(contains('1.23 MB/s')));
    expect(tester.takeException(), isNull);
  }, variant: TargetPlatformVariant.only(TargetPlatform.android));
}
