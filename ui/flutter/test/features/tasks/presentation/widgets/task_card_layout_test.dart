import 'package:flutter/foundation.dart';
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

Future<void> _pumpCard(
  WidgetTester tester, {
  required Size size,
  required double textScale,
  required TargetPlatform platform,
  TaskRecord task = _busy,
  TextScaler? scaler,
}) async {
  debugDefaultTargetPlatformOverride = platform;
  addTearDown(() => debugDefaultTargetPlatformOverride = null);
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

void main() {
  // The three combinations the maintainer measured as overflowing.
  for (final (width, textScale, platform) in [
    (360.0, 1.5, TargetPlatform.android),
    (390.0, 2.0, TargetPlatform.android),
    (1280.0, 1.25, TargetPlatform.windows),
  ]) {
    testWidgets('the card lays out without overflow at ${width.toInt()} / $textScale', (tester) async {
      await _pumpCard(tester, size: Size(width, 400), textScale: textScale, platform: platform);
      expect(tester.takeException(), isNull);
      // The whole card stays inside the viewport, which is what the bottom
      // overflow broke on the wide layout.
      final rect = tester.getRect(find.byType(TaskCard));
      expect(rect.left, greaterThanOrEqualTo(0));
      expect(rect.right, lessThanOrEqualTo(width));
      expect(rect.bottom, lessThanOrEqualTo(400));
    });
  }

  testWidgets('a non-linear text scale does not overflow the card', (tester) async {
    // 360 dp at Android 14's largest font setting: the small meta text grows
    // more than the name does, so the values have to wrap.
    await _pumpCard(
      tester,
      size: const Size(360, 400),
      textScale: 2.2,
      platform: TargetPlatform.android,
      scaler: const _NonLinearScaler(),
    );
    expect(tester.takeException(), isNull);
    final card = tester.getRect(find.byType(TaskCard));
    expect(card.bottom, lessThanOrEqualTo(400));
  });

  testWidgets('a narrow card moves the meta values to a second line', (tester) async {
    await _pumpCard(tester, size: const Size(360, 400), textScale: 1.5, platform: TargetPlatform.android);
    final sizeLine = tester.getTopLeft(find.text('1.2 GB / 2.0 GB'));
    final speedLine = tester.getTopLeft(find.text('12.34 MB/s'));
    expect(speedLine.dy, greaterThan(sizeLine.dy + 4));
    expect(tester.takeException(), isNull);
  });

  testWidgets('a wide card keeps the meta values on one line', (tester) async {
    await _pumpCard(tester, size: const Size(1280, 400), textScale: 1, platform: TargetPlatform.windows);
    final sizeLine = tester.getTopLeft(find.text('1.2 GB / 2.0 GB'));
    final speedLine = tester.getTopLeft(find.text('12.34 MB/s'));
    expect(speedLine.dy, moreOrLessEquals(sizeLine.dy, epsilon: 2));
  });

  testWidgets('the desktop card grows with the text size', (tester) async {
    // At 150% the name row and the meta line no longer fit in the 72 px row,
    // so the card has to take the height its content needs.
    await _pumpCard(tester, size: const Size(1280, 400), textScale: 1.5, platform: TargetPlatform.windows);
    expect(tester.takeException(), isNull);
    final rect = tester.getRect(find.byType(TaskCard));
    expect(rect.height, greaterThan(AppDesignTokens.taskRowHeight));
    final meta = tester.getRect(find.text('1.2 GB / 2.0 GB'));
    expect(meta.bottom, lessThanOrEqualTo(rect.bottom));
  });

  testWidgets('the completed card keeps its row height and stays inside it', (tester) async {
    await _pumpCard(
      tester,
      size: const Size(1280, 400),
      textScale: 1.25,
      platform: TargetPlatform.windows,
      task: _done,
    );
    expect(tester.takeException(), isNull);
    final rect = tester.getRect(find.byType(TaskCard));
    expect(rect.height, greaterThanOrEqualTo(AppDesignTokens.taskRowHeight));
    final meta = tester.getRect(find.text('2.0 GB'));
    expect(meta.bottom, lessThanOrEqualTo(rect.bottom));
  });

  testWidgets('a tablet in landscape keeps the Android touch target', (tester) async {
    await _pumpCard(tester, size: const Size(800, 400), textScale: 1, platform: TargetPlatform.android);
    final action = tester.getSize(find.byType(TaskCardActionButton).first);
    expect(action.width, greaterThanOrEqualTo(48));
    expect(action.height, greaterThanOrEqualTo(48));
  });

  testWidgets('a narrow desktop window keeps the mouse sized target', (tester) async {
    await _pumpCard(tester, size: const Size(800, 400), textScale: 1, platform: TargetPlatform.windows);
    final action = tester.getSize(find.byType(TaskCardActionButton).first);
    expect(action.width, AppDensity.desktop.actionTapTarget);
    expect(action.width, inInclusiveRange(28, 32));
  });
}
