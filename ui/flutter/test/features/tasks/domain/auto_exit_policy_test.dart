import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/api/model/task.dart' as api;
import 'package:gopeed/features/tasks/domain/auto_exit_policy.dart';

api.Task autoExitTask({
  String id = 'task',
  String status = 'done',
  bool uploading = false,
  String extractStatus = '',
}) {
  return api.Task.fromJson({
    'id': id,
    'name': '$id.bin',
    'protocol': 'http',
    'status': status,
    'uploading': uploading,
    'createdAt': '2026-01-01T00:00:00Z',
    'updatedAt': '2026-01-01T00:00:00Z',
    'meta': {
      'req': {'url': 'https://example.com/$id'},
      'opts': {'path': '/downloads', 'name': '$id.bin', 'size': 10},
    },
    'progress': {
      'used': 0,
      'speed': 0,
      'downloaded': 10,
      'uploadSpeed': 0,
      'uploaded': 0,
      'extractStatus': extractStatus,
    },
  });
}

void main() {
  test('only settled non-empty task lists are ready for auto exit', () {
    expect(allTasksSettledForAutoExit(const []), isFalse);
    expect(allTasksSettledForAutoExit([autoExitTask()]), isTrue);
    for (final status in ['ready', 'running', 'pause', 'wait', 'error']) {
      expect(allTasksSettledForAutoExit([autoExitTask(status: status)]), isFalse, reason: status);
      expect(taskIsActivelyDownloading(autoExitTask(status: status)), status == 'ready' || status == 'running' || status == 'wait');
    }
    expect(allTasksSettledForAutoExit([autoExitTask(uploading: true)]), isFalse);
    for (final extractStatus in ['queued', 'waitingParts', 'extracting', 'error']) {
      expect(
        allTasksSettledForAutoExit([autoExitTask(extractStatus: extractStatus)]),
        isFalse,
        reason: extractStatus,
      );
    }
    expect(allTasksSettledForAutoExit([autoExitTask(extractStatus: 'done')]), isTrue);
  });

  test('disabled setting never exits and clears armed state', () {
    final policy = AutoExitPolicy();
    expect(policy.shouldAutoExit(enabled: false, tasks: [autoExitTask(status: 'running')]), isFalse);
    expect(policy.armed, isFalse);
    expect(policy.shouldAutoExit(enabled: false, tasks: [autoExitTask()]), isFalse);
    expect(policy.shouldAutoExit(enabled: true, tasks: [autoExitTask()]), isFalse);
  });

  test('stale done history does not exit at startup until a task runs in this session', () {
    final policy = AutoExitPolicy();
    expect(policy.shouldAutoExit(enabled: true, tasks: [autoExitTask(id: 'old')]), isFalse);
    expect(policy.armed, isFalse);

    expect(
      policy.shouldAutoExit(enabled: true, tasks: [autoExitTask(id: 'old'), autoExitTask(id: 'new', status: 'running')]),
      isFalse,
    );
    expect(policy.armed, isTrue);
    expect(policy.shouldAutoExit(enabled: true, tasks: [autoExitTask(id: 'old'), autoExitTask(id: 'new')]), isTrue);
  });

  test('fast completion event arms the policy without an observed running snapshot', () {
    final policy = AutoExitPolicy();
    policy.noteTaskDone();
    expect(policy.shouldAutoExit(enabled: true, tasks: [autoExitTask(id: 'fast')]), isTrue);
  });

  test('empty task list never exits even when armed', () {
    final policy = AutoExitPolicy()..noteTaskDone();
    expect(policy.shouldAutoExit(enabled: true, tasks: const []), isFalse);
    expect(policy.armed, isTrue);
  });

  test('error, paused, waiting and uploading tasks block exit', () {
    final policy = AutoExitPolicy();
    for (final task in [
      autoExitTask(status: 'error'),
      autoExitTask(status: 'pause'),
      autoExitTask(status: 'wait'),
      autoExitTask(uploading: true),
      autoExitTask(extractStatus: 'extracting'),
    ]) {
      policy.noteTaskDone();
      expect(policy.shouldAutoExit(enabled: true, tasks: [autoExitTask(id: 'done'), task]), isFalse);
    }
    policy.noteTaskDone();
    expect(
      policy.shouldAutoExit(enabled: true, tasks: [autoExitTask(id: 'done'), autoExitTask(id: 'seeding')]),
      isTrue,
    );
  });

  test('turning the setting off resets the armed session state', () {
    final policy = AutoExitPolicy();
    policy.shouldAutoExit(enabled: true, tasks: [autoExitTask(status: 'running')]);
    expect(policy.armed, isTrue);
    expect(policy.shouldAutoExit(enabled: false, tasks: [autoExitTask()]), isFalse);
    expect(policy.armed, isFalse);
    expect(policy.shouldAutoExit(enabled: true, tasks: [autoExitTask()]), isFalse);
  });
}
