import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/app/application/taskbar_progress_controller.dart';
import 'package:gopeed/features/tasks/application/tasks_controller.dart';
import 'package:gopeed/features/tasks/domain/task_record.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  const channel = MethodChannel('window_manager');
  final calls = <double>[];

  setUp(() {
    calls.clear();
    debugDefaultTargetPlatformOverride = TargetPlatform.windows;
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel, (call) async {
      expect(call.method, 'setProgressBar');
      calls.add((call.arguments as Map)['progress'] as double);
      return null;
    });
  });
  tearDown(() {
    debugDefaultTargetPlatformOverride = null;
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel, null);
  });

  test('Windows task snapshots update the native indicator and disposal clears it', () async {
    final container = ProviderContainer(overrides: [tasksControllerProvider.overrideWith(_Tasks.new)]);
    addTearDown(container.dispose);
    final subscription = container.listen(taskbarProgressControllerProvider, (_, _) {});
    await container.read(tasksControllerProvider.future);
    await container.pump();
    expect(calls, [-1]);

    final tasks = container.read(tasksControllerProvider.notifier) as _Tasks;
    tasks.replace(TasksState(tasks: [_task(25)]));
    await container.pump();
    expect(calls.last, 0.25);
    tasks.replace(TasksState(tasks: [_task(25)]));
    await container.pump();
    expect(calls, [-1, 0.25]);

    tasks.loading();
    await container.pump();
    tasks.failed();
    await container.pump();
    expect(calls, [-1, 0.25]);

    tasks.replace(const TasksState(tasks: []));
    await container.pump();
    expect(calls.last, -1);
    tasks.replace(TasksState(tasks: [_task(50)]));
    await container.pump();
    expect(calls.last, 0.5);

    subscription.close();
    await container.pump();
    await Future<void>.delayed(Duration.zero);
    expect(calls.last, -1);
  }, skip: kIsWeb);

  for (final platform in TargetPlatform.values.where((value) => value != TargetPlatform.windows)) {
    test('$platform does not initialize tasks or call the native taskbar API', () async {
      debugDefaultTargetPlatformOverride = platform;
      final container = ProviderContainer(
        overrides: [tasksControllerProvider.overrideWith(() => throw StateError('Tasks should not be initialized'))],
      );
      final subscription = container.listen(taskbarProgressControllerProvider, (_, _) {});
      await container.pump();
      expect(calls, isEmpty);
      subscription.close();
      container.dispose();
    });
  }
}

class _Tasks extends TasksController {
  @override
  Future<TasksState> build() async => const TasksState(tasks: []);

  void replace(TasksState next) => state = AsyncData(next);
  void loading() => state = const AsyncLoading();
  void failed() => state = AsyncError(StateError('refresh failed'), StackTrace.current);
}

TaskRecord _task(int downloaded) => TaskRecord(
  id: 'task',
  name: 'file.bin',
  status: TaskStatus.downloading,
  downloaded: '$downloaded',
  downloadedBytes: downloaded,
  totalBytes: 100,
  url: 'https://example.com/file.bin',
  storagePath: '/downloads/file.bin',
  files: const [],
  uploading: false,
);
