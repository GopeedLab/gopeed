import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/api/model/task.dart' as api;
import 'package:gopeed/features/tasks/domain/auto_exit_policy.dart';

import '../support/auto_exit_task_fixture.dart';

/// Feeds the same snapshot until the policy requests exit.
bool pollUntilAutoExit(AutoExitPolicy policy, List<api.Task> tasks, {int? polls}) {
  final limit = polls ?? policy.requiredSettledPolls;
  for (var i = 0; i < limit; i++) {
    if (policy.shouldAutoExit(enabled: true, tasks: tasks)) return true;
  }
  return false;
}

void main() {
  test('only settled non-empty task lists are ready for auto exit', () {
    expect(allTasksSettledForAutoExit(const []), isFalse);
    expect(allTasksSettledForAutoExit([autoExitTask()]), isTrue);
    for (final status in ['ready', 'running', 'pause', 'wait', 'error']) {
      expect(allTasksSettledForAutoExit([autoExitTask(status: status)]), isFalse, reason: status);
      expect(
        taskIsActivelyDownloading(autoExitTask(status: status)),
        status == 'ready' || status == 'running' || status == 'wait',
      );
    }
    expect(allTasksSettledForAutoExit([autoExitTask(uploading: true)]), isFalse);
    for (final extractStatus in ['queued', 'waitingParts', 'extracting', 'error']) {
      expect(allTasksSettledForAutoExit([autoExitTask(extractStatus: extractStatus)]), isFalse, reason: extractStatus);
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
    for (var i = 0; i < AutoExitPolicy.defaultRequiredSettledPolls; i++) {
      expect(policy.shouldAutoExit(enabled: true, tasks: [autoExitTask(id: 'old')]), isFalse);
    }
    expect(policy.armed, isFalse);

    expect(
      policy.shouldAutoExit(
        enabled: true,
        tasks: [
          autoExitTask(id: 'old'),
          autoExitTask(id: 'new', status: 'running'),
        ],
      ),
      isFalse,
    );
    expect(policy.armed, isTrue);
    expect(pollUntilAutoExit(policy, [autoExitTask(id: 'old'), autoExitTask(id: 'new', status: 'running')]), isFalse);
    expect(pollUntilAutoExit(policy, [autoExitTask(id: 'old'), autoExitTask(id: 'new')]), isTrue);
  });

  test('fast completion event arms the policy without an observed running snapshot', () {
    final policy = AutoExitPolicy();
    policy.noteTaskDone();
    expect(policy.shouldAutoExit(enabled: true, tasks: [autoExitTask(id: 'fast')]), isFalse);
    expect(policy.settledPolls, 1);
    expect(pollUntilAutoExit(policy, [autoExitTask(id: 'fast')], polls: policy.requiredSettledPolls - 1), isTrue);
  });

  test('empty task list never exits even when armed', () {
    final policy = AutoExitPolicy()..noteTaskDone();
    expect(policy.shouldAutoExit(enabled: true, tasks: const []), isFalse);
    expect(policy.armed, isTrue);
    expect(policy.settledPolls, 0);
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
      expect(
        policy.shouldAutoExit(
          enabled: true,
          tasks: [
            autoExitTask(id: 'done'),
            task,
          ],
        ),
        isFalse,
      );
      expect(policy.settledPolls, 0);
    }
    policy.noteTaskDone();
    expect(pollUntilAutoExit(policy, [autoExitTask(id: 'done'), autoExitTask(id: 'seeding')]), isTrue);
  });

  test('requires consecutive settled polls and restarts the window on a new completion event', () {
    final policy = AutoExitPolicy();
    final settled = [autoExitTask(id: 'first')];

    policy.noteTaskDone();
    expect(policy.shouldAutoExit(enabled: true, tasks: settled), isFalse);
    expect(policy.shouldAutoExit(enabled: true, tasks: settled), isFalse);
    expect(policy.settledPolls, 2);

    // A follow-up completion event restarts the window even if the snapshot is settled.
    policy.noteTaskDone();
    expect(policy.settledPolls, 0);
    expect(policy.shouldAutoExit(enabled: true, tasks: settled), isFalse);
    expect(policy.shouldAutoExit(enabled: true, tasks: settled), isFalse);
    expect(policy.shouldAutoExit(enabled: true, tasks: settled), isTrue);
  });

  test('a new active task resets the settled poll window and re-arms', () {
    final policy = AutoExitPolicy();
    final done = [autoExitTask(id: 'first')];
    final followUp = [autoExitTask(id: 'first'), autoExitTask(id: 'follow-up', status: 'running')];

    policy.noteTaskDone();
    expect(policy.shouldAutoExit(enabled: true, tasks: done), isFalse);
    expect(policy.shouldAutoExit(enabled: true, tasks: done), isFalse);
    expect(policy.shouldAutoExit(enabled: true, tasks: followUp), isFalse);
    expect(policy.settledPolls, 0);
    expect(policy.armed, isTrue);

    final settledFollowUp = [autoExitTask(id: 'first'), autoExitTask(id: 'follow-up')];
    expect(policy.shouldAutoExit(enabled: true, tasks: settledFollowUp), isFalse);
    expect(policy.shouldAutoExit(enabled: true, tasks: settledFollowUp), isFalse);
    expect(policy.shouldAutoExit(enabled: true, tasks: settledFollowUp), isTrue);
  });

  test('stable poll threshold is configurable', () {
    final policy = AutoExitPolicy(requiredSettledPolls: 2)..noteTaskDone();
    expect(policy.shouldAutoExit(enabled: true, tasks: [autoExitTask()]), isFalse);
    expect(policy.shouldAutoExit(enabled: true, tasks: [autoExitTask()]), isTrue);
  });

  test('turning the setting off resets the armed session state', () {
    final policy = AutoExitPolicy();
    policy.shouldAutoExit(enabled: true, tasks: [autoExitTask(status: 'running')]);
    expect(policy.armed, isTrue);
    expect(policy.shouldAutoExit(enabled: false, tasks: [autoExitTask()]), isFalse);
    expect(policy.armed, isFalse);
    expect(policy.settledPolls, 0);
    expect(policy.shouldAutoExit(enabled: true, tasks: [autoExitTask()]), isFalse);
  });
}
