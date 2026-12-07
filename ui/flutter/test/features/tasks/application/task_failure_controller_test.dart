import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/core/common/task_event.dart';
import 'package:gopeed/features/tasks/application/task_failure_controller.dart';

TaskEvent _event(TaskEventType type, {String taskId = 'task-1', String? error}) =>
    TaskEvent(type: type, taskId: taskId, name: 'file.zip', error: error);

void main() {
  test('a task.error event records the reason for its task', () {
    final failures = applyTaskFailureEvent(const {}, _event(TaskEventType.error, error: 'connection reset by peer'));

    expect(failures, {'task-1': 'connection reset by peer'});
  });

  test('a task.done event drops the reason so a finished retry is not called failed', () {
    final failures = applyTaskFailureEvent(
      const {'task-1': 'connection reset by peer'},
      _event(TaskEventType.done),
    );

    expect(failures, isEmpty);
  });

  test('a task.done event for another task keeps the recorded reason', () {
    final failures = applyTaskFailureEvent(
      const {'task-1': 'timeout'},
      _event(TaskEventType.done, taskId: 'task-2'),
    );

    expect(failures, {'task-1': 'timeout'});
  });

  test('an event without a reason keeps the previous message instead of blanking it', () {
    for (final error in [null, '', '   ']) {
      final failures = applyTaskFailureEvent(
        const {'task-1': 'timeout'},
        _event(TaskEventType.error, error: error),
      );

      expect(failures, {'task-1': 'timeout'}, reason: 'error: ${error ?? '<null>'}');
    }
  });

  test('an error event for an unknown task is added without touching the others', () {
    final failures = applyTaskFailureEvent(
      const {'task-1': 'timeout'},
      _event(TaskEventType.error, taskId: 'task-9', error: 'http request fail, code: 404'),
    );

    expect(failures, {'task-1': 'timeout', 'task-9': 'http request fail, code: 404'});
  });

  test('events that carry no task id are ignored', () {
    final failures = applyTaskFailureEvent(const {}, _event(TaskEventType.error, taskId: '', error: 'boom'));

    expect(failures, isEmpty);
  });

  test('re-applying the same reason returns the same map instance', () {
    const current = {'task-1': 'timeout'};
    final failures = applyTaskFailureEvent(current, _event(TaskEventType.error, error: 'timeout'));

    expect(identical(failures, current), isTrue);
  });
}
