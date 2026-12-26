import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/api/model/create_task_batch.dart';
import 'package:gopeed/api/model/downloader_config.dart';
import 'package:gopeed/core/capabilities/app_capabilities.dart';
import 'package:gopeed/core/capabilities/capability_rpc.dart';
import 'package:gopeed/core/capabilities/gopeed_capability.dart';
import 'package:gopeed/features/tasks/application/download_progress_submission.dart';
import 'package:gopeed/features/tasks/application/download_progress_window_controller.dart';

DownloadProgressSubmission single(String id) => DownloadProgressSubmission(
  group: false,
  topLevelCount: 1,
  result: CreateTaskBatchResult(taskIds: [id]),
);

DownloadProgressSubmission group(String parentId, int memberCount) =>
    DownloadProgressSubmission(
      group: true,
      topLevelCount: memberCount,
      result: CreateTaskBatchResult(
        taskIds: List.generate(memberCount, (i) => '$parentId-$i'),
        parentId: parentId,
      ),
    );

void main() {
  late _Config config;
  late ProviderContainer container;
  late _Windows windows;

  setUp(() {
    debugDefaultTargetPlatformOverride = TargetPlatform.windows;
    config = _Config();
    final registry = CapabilityRegistry(createAppCapabilityCodecs())
      ..bind(
        GopeedMethods.getConfig,
        (_) =>
            DownloaderConfig()
              ..extra.showDownloadProgressWindow = config.enabled,
      );
    container = ProviderContainer(
      overrides: [
        appCapabilitiesProvider.overrideWithValue(
          AppCapabilities(LocalCapabilityInvoker(registry)),
        ),
        downloadProgressWindowControllerProvider.overrideWith(_Windows.new),
      ],
    );
    windows = container.read(
      downloadProgressWindowControllerProvider.notifier,
    ) as _Windows;
  });

  tearDown(() {
    container.dispose();
    debugDefaultTargetPlatformOverride = null;
  });

  test('a single standalone task opens its task ID once', () async {
    await windows.submissionSucceeded([single('task-1')]);
    expect(windows.opened, ['task-1']);
  });

  test(
    'a single group opens its parent ID regardless of member count',
    () async {
      await windows.submissionSucceeded([group('parent-1', 3)]);
      expect(windows.opened, ['parent-1']);
    },
  );

  test('multiple independent tasks, groups or a mix open nothing', () async {
    await windows.submissionSucceeded([single('a'), single('b')]);
    await windows.submissionSucceeded([group('g1', 2), group('g2', 2)]);
    await windows.submissionSucceeded([group('g1', 2), single('a')]);
    final hundred = List.generate(100, (i) => 'task-$i');
    await windows.submissionSucceeded([
      DownloadProgressSubmission(
        group: false,
        topLevelCount: hundred.length,
        result: CreateTaskBatchResult(taskIds: hundred),
      ),
    ]);
    expect(windows.opened, isEmpty);
  });

  test('separate single submissions each open their own window', () async {
    await windows.submissionSucceeded([single('first')]);
    await windows.submissionSucceeded([single('second')]);
    expect(windows.opened, ['first', 'second']);
  });

  test('partial results or incomplete task IDs never open a window', () async {
    await windows.submissionSucceeded([
      DownloadProgressSubmission(group: true, topLevelCount: 2),
      single('only-success'),
    ]);
    await windows.submissionSucceeded([
      DownloadProgressSubmission(
        group: true,
        topLevelCount: 2,
        result: CreateTaskBatchResult(taskIds: ['a', 'b']),
      ),
    ]);
    await windows.submissionSucceeded([
      DownloadProgressSubmission(
        group: false,
        topLevelCount: 1,
        result: CreateTaskBatchResult(taskIds: const []),
      ),
    ]);
    await windows.submissionSucceeded([
      DownloadProgressSubmission(
        group: false,
        topLevelCount: 1,
        result: CreateTaskBatchResult(taskIds: const ['a', 'b']),
      ),
    ]);
    expect(windows.opened, isEmpty);
  });

  test('the saved off setting suppresses opening', () async {
    config.enabled = false;
    await windows.submissionSucceeded([single('disabled')]);
    expect(windows.opened, isEmpty);
  });

  for (final platform in [
    TargetPlatform.linux,
    TargetPlatform.android,
    TargetPlatform.iOS,
  ]) {
    test('$platform does not open progress windows', () async {
      debugDefaultTargetPlatformOverride = platform;
      await windows.submissionSucceeded([single('manual')]);
      expect(windows.opened, isEmpty);
    });
  }

  test(
    'opening is best effort and does not fail a successful submission',
    () async {
      windows.failOpen = true;
      await windows.submissionSucceeded([single('task-1')]);
      expect(windows.opened, isEmpty);
    },
  );
}

class _Config {
  bool enabled = true;
}

class _Windows extends DownloadProgressWindowController {
  final opened = <String>[];
  bool failOpen = false;

  @override
  Future<void> openWindow(String taskId) async {
    if (failOpen) throw StateError('window unavailable');
    opened.add(taskId);
  }
}
