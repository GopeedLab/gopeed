import 'package:flutter/material.dart' show Icons;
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

  testWidgets('a phone meta line shows the total size and the download speed only', (tester) async {
    // Even with room for more, the phone layout stops at two values: the
    // progress bar above already carries the percentage and the remaining time.
    await _pumpCard(tester, size: const Size(390, 400), textScale: 1);
    final bar = tester.getRect(find.byType(TaskCardProgressBar));
    final size = _metaRect(tester, find.text('2.0 GB'));
    final speed = _metaRect(tester, find.text('12.34 MB/s'));
    expect(size.left, moreOrLessEquals(bar.left, epsilon: 1));
    expect(speed.right, moreOrLessEquals(bar.right, epsilon: 1));
    expect(speed.center.dy, moreOrLessEquals(size.center.dy, epsilon: 2));
    // A task that downloads and uploads at the same time shows the download
    // speed; the pair, the percentage and the remaining time stay in details.
    expect(find.text('1.23 MB/s'), findsNothing);
    expect(find.text('1.2 GB / 2.0 GB'), findsNothing);
    expect(find.text('60%'), findsNothing);
    expect(tester.takeException(), isNull);
  }, variant: TargetPlatformVariant.only(TargetPlatform.android));

  testWidgets('the phone meta line keeps its two values at the largest text size', (tester) async {
    await _pumpCard(tester, size: const Size(390, 400), textScale: 2.0);
    expect(tester.takeException(), isNull);
    // Both values still fit and still share one line: the left one starts the
    // line and the right one ends it.
    final bar = tester.getRect(find.byType(TaskCardProgressBar));
    final size = _metaRect(tester, find.text('2.0 GB'));
    final speed = _metaRect(tester, find.text('12.34 MB/s'));
    expect(size.left, moreOrLessEquals(bar.left, epsilon: 1));
    expect(speed.right, moreOrLessEquals(bar.right, epsilon: 1));
    expect(speed.center.dy, moreOrLessEquals(size.center.dy, epsilon: 2));
    expect(find.text('1.23 MB/s'), findsNothing);
  }, variant: TargetPlatformVariant.only(TargetPlatform.android));

  for (final (platform, width, scale) in [
    (TargetPlatform.android, 320.0, 1.0),
    (TargetPlatform.iOS, 390.0, 1.5),
    (TargetPlatform.macOS, 719.0, 1.0),
  ]) {
    testWidgets('completion preserves the compact layout at $width', (tester) async {
      final size = Size(width, 400);
      await _pumpCard(tester, size: size, textScale: scale);
      final card = tester.getRect(find.byType(TaskCard));
      final icon = tester.getRect(find.byType(TaskCardIcon));
      final title = tester.getTopLeft(find.byType(MiddleEllipsisText));
      final meta = tester.getTopLeft(find.text('2.0 GB'));
      final bar = tester.getRect(find.byType(TaskCardProgressBar));
      expect(icon.size, const Size.square(AppDesignTokens.compactTaskIconSize));
      expect(bar.top - icon.bottom, greaterThanOrEqualTo(AppDesignTokens.space8));
      expect(meta.dy - bar.bottom, greaterThanOrEqualTo(AppDesignTokens.space8));

      await _pumpCard(tester, size: size, textScale: scale, task: _done);
      expect(find.byType(TaskCardProgressBar), findsNothing);
      expect(tester.getRect(find.byType(TaskCard)), card);
      expect(tester.getRect(find.byType(TaskCardIcon)), icon);
      expect(tester.getTopLeft(find.byType(MiddleEllipsisText)), title);
      expect(tester.getTopLeft(find.text('2.0 GB')), meta);
      expect(tester.takeException(), isNull);
    }, variant: TargetPlatformVariant.only(platform));
  }

  testWidgets('a failed phone card keeps its error action when the label no longer fits', (tester) async {
    const failed = TaskRecord(
      id: 'failed',
      name: 'archive.zip',
      status: TaskStatus.failed,
      downloaded: '1.2 GB',
      total: '2.0 GB',
      progress: 0.6,
      url: 'https://example.com/archive.zip',
      storagePath: '/downloads/archive.zip',
      files: [],
      uploading: false,
    );
    await _pumpCard(tester, size: const Size(390, 400), textScale: 1, task: failed);
    expect(find.text('Failed'), findsOneWidget);
    expect(tester.widget<Text>(find.text('Failed')).style?.decoration, TextDecoration.underline);

    await _pumpCard(tester, size: const Size(320, 400), textScale: 2, task: failed);
    expect(find.text('2.0 GB'), findsOneWidget);
    expect(find.text('Failed'), findsOneWidget);
    expect(tester.takeException(), isNull);
  }, variant: TargetPlatformVariant.only(TargetPlatform.android));

  testWidgets('the phone meta line follows the task state', (tester) async {
    await _pumpCard(tester, size: const Size(390, 400), textScale: 1, task: _paused);
    expect(find.text('630 MB'), findsOneWidget);
    expect(find.text('Pause'), findsOneWidget);

    await _pumpCard(
      tester,
      size: const Size(390, 400),
      textScale: 1,
      task: const TaskRecord(
        id: 'waiting',
        name: 'waiting-task.iso',
        status: TaskStatus.downloading,
        downloaded: '410 MB',
        total: '630 MB',
        progress: 0.65,
        url: 'https://example.com/waiting.iso',
        storagePath: '/downloads/waiting.iso',
        files: [],
        uploading: false,
        waiting: true,
      ),
    );
    expect(find.text('630 MB'), findsOneWidget);
    expect(find.text('Waiting'), findsOneWidget);

    await _pumpCard(tester, size: const Size(390, 400), textScale: 1, task: _done);
    expect(find.text('2.0 GB'), findsOneWidget);
    expect(find.text('Completed'), findsOneWidget);
    expect(find.text('12.34 MB/s'), findsNothing);
  }, variant: TargetPlatformVariant.only(TargetPlatform.android));

  testWidgets('a seeding phone card shows the upload speed', (tester) async {
    // Once every byte is on disk the download speed is a frozen zero; the rate
    // that matters is the upload one, even though the task is still running.
    const seed = TaskRecord(
      id: 'seed',
      name: 'archlinux-2026.12.01-x86_64.iso',
      status: TaskStatus.downloading,
      downloaded: '1.1 GB',
      total: '1.1 GB',
      speed: '0 B/s',
      uploadSpeed: '2.2 MB/s',
      progress: 1,
      url: 'magnet:?xt=urn:btih:seed',
      storagePath: '/downloads/archlinux.iso',
      files: [],
      uploading: true,
    );
    await _pumpCard(tester, size: const Size(390, 400), textScale: 1, task: seed);
    expect(find.text('2.2 MB/s'), findsOneWidget);
    expect(find.text('0 B/s'), findsNothing);
    expect(find.byIcon(Icons.north), findsOneWidget);
    expect(tester.takeException(), isNull);
  }, variant: TargetPlatformVariant.only(TargetPlatform.android));

  testWidgets('an English meta line at the largest text size stays inside the card', (tester) async {
    // Long English labels do not shrink with the text size; the two values
    // have to keep sharing one line instead of pushing the card wider.
    await _pumpCard(tester, size: const Size(390, 400), textScale: 2.0, task: _paused);
    expect(tester.takeException(), isNull);
    final card = tester.getRect(find.byType(TaskCard));
    expect(card.left, greaterThanOrEqualTo(0));
    expect(card.right, lessThanOrEqualTo(390));
    expect(find.text('630 MB'), findsOneWidget);
    expect(find.text('Pause'), findsOneWidget);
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

  for (final (platform, label, size) in [
    (TargetPlatform.android, 'phone', const Size(360, 400)),
    (TargetPlatform.windows, 'desktop', const Size(760, 400)),
  ]) {
    testWidgets('a long $label name keeps its start and its tail', (tester) async {
      await _pumpCard(tester, size: size, textScale: 1);
      final names = tester
          .widgetList<Text>(find.byType(Text))
          .map((text) => text.data ?? '')
          .where((text) => text.contains('…'))
          .toList();
      expect(names, isNotEmpty);
      // Both layouts use the same middle ellipsis: the start stays, and the
      // extension stays with the tail in front of it.
      expect(names.first, startsWith('a-r'));
      expect(names.first, endsWith('.gz'));
      expect(names.first.length, lessThan('a-rather-long-archive-name-for-the-list.tar.gz'.length));
    }, variant: TargetPlatformVariant.only(platform));
  }

  for (final (platform, label, size) in [
    (TargetPlatform.android, 'phone', const Size(390, 400)),
    (TargetPlatform.windows, 'desktop', const Size(720, 400)),
  ]) {
    testWidgets('on the $label, two files that differ only in the episode stay apart', (tester) async {
      // The wide and the narrow layout have to share the rule the maintainer
      // asked for; a trailing ellipsis loses the episode on both.
      final names = <String>[];
      for (final episode in ['01', '02']) {
        final name = '城市漫步-上海-一个非常长的文件名用来测试中间省略规则确实会保留开头的若干字符-第$episode集.mp4';
        await _pumpCard(
          tester,
          size: size,
          textScale: 1,
          task: TaskRecord(
            id: episode,
            name: name,
            status: TaskStatus.completed,
            downloaded: '2.0 GB',
            total: '2.0 GB',
            progress: 1,
            url: 'https://example.com/$name',
            storagePath: '/downloads/$name',
            files: const [],
            uploading: false,
          ),
        );
        final shown = tester
            .widgetList<Text>(find.byType(Text))
            .map((text) => text.data ?? '')
            .where((text) => text.contains('…'))
            .toList();
        expect(shown, isNotEmpty, reason: '$name was not shortened');
        expect(shown.first, endsWith('.mp4'));
        expect(tester.takeException(), isNull);
        names.add(shown.first);
      }
      expect(names[0], isNot(names[1]));
      expect(names[0], contains('1'));
      expect(names[1], contains('2'));
    }, variant: TargetPlatformVariant.only(platform));
  }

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

  testWidgets(
    'desktop completion hides progress without moving the title, icon or metadata',
    (tester) async {
      await _pumpCard(tester, size: const Size(1280, 400), textScale: 1);
      final title = tester.getRect(find.byType(MiddleEllipsisText));
      final icon = tester.getRect(find.byType(TaskCardIcon));
      final meta = tester.getTopLeft(find.text('1.2 GB / 2.0 GB'));
      expect(find.byType(TaskCardProgressBar), findsOneWidget);
      await _pumpCard(tester, size: const Size(1280, 400), textScale: 1, task: _done);
      expect(find.byType(TaskCardProgressBar), findsNothing);
      expect(tester.getRect(find.byType(TaskCardIcon)), icon);
      expect(tester.getTopLeft(find.text('2.0 GB')), meta);
      expect(tester.getRect(find.byType(MiddleEllipsisText)), title);
      expect(tester.getTopLeft(find.byType(TaskCardIcon)).dy, closeTo(title.top, 2));
    },
    variant: TargetPlatformVariant.only(TargetPlatform.windows),
  );

  testWidgets('the completed card stays inside its row', (tester) async {
    await _pumpCard(tester, size: const Size(1280, 400), textScale: 1.25, task: _done);
    expect(tester.takeException(), isNull);
    final rect = tester.getRect(find.byType(TaskCard));
    expect(rect.height, greaterThanOrEqualTo(AppDesignTokens.taskRowHeight));
    expect(tester.getCenter(find.byType(TaskCardIcon)).dy, closeTo(rect.center.dy, 0.5));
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
    // The phone layout starts with the total size and ends with the state.
    final size = tester.getRect(find.text('630 MB'));
    final state = tester.getRect(find.text('Pause'));
    expect(size.left, moreOrLessEquals(bar.left, epsilon: 1));
    expect(state.right, moreOrLessEquals(bar.right, epsilon: 1));
    expect(tester.takeException(), isNull);
  }, variant: TargetPlatformVariant.only(TargetPlatform.android));

  testWidgets('the wide layout still shows more than the phone one', (tester) async {
    // The phone layout is fixed to two values; a pad or a desktop window at
    // 720 dp and above keeps the transferred bytes, both speeds and the state.
    await _pumpCard(tester, size: const Size(1280, 400), textScale: 1);
    expect(find.text('1.2 GB / 2.0 GB'), findsOneWidget);
    expect(find.text('12.34 MB/s'), findsOneWidget);
    expect(find.text('1.23 MB/s'), findsOneWidget);
    final bar = tester.getRect(find.byType(TaskCardProgressBar));
    final size = _metaRect(tester, find.text('1.2 GB / 2.0 GB'));
    expect(size.left, moreOrLessEquals(bar.left, epsilon: 1));
    expect(tester.takeException(), isNull);
  }, variant: TargetPlatformVariant.only(TargetPlatform.windows));

  testWidgets('a tablet keeps the wide layout above the 720 dp breakpoint', (tester) async {
    await _pumpCard(tester, size: const Size(800, 400), textScale: 1);
    expect(find.text('1.2 GB / 2.0 GB'), findsOneWidget);
    expect(find.text('1.23 MB/s'), findsOneWidget);
    expect(find.text('2.0 GB'), findsNothing);
  }, variant: TargetPlatformVariant.only(TargetPlatform.android));
}
