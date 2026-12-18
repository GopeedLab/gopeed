import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/api/model/task.dart' as api;
import 'package:gopeed/core/common/task_event.dart';
import 'package:gopeed/features/tasks/application/auto_exit_watch.dart';
import 'package:gopeed/features/tasks/domain/auto_exit_policy.dart';

import '../support/auto_exit_task_fixture.dart';

class _Warning {
  _Warning(this.message, this.error, this.stackTrace);

  final String message;
  final Object? error;
  final StackTrace? stackTrace;
}

const _slowPoll = Duration(hours: 1);

void main() {
  test('all-done startup history never exits without a session completion', () async {
    var exitCalls = 0;
    final watch = AutoExitWatch(
      isEnabled: () => true,
      loadTasks: () async => [autoExitTask(id: 'history')],
      exit: () async => exitCalls++,
      pollInterval: _slowPoll,
    );

    for (var i = 0; i < 5; i++) {
      await watch.check();
    }

    expect(exitCalls, 0);
    expect(watch.triggered, isFalse);
    expect(watch.policy.armed, isFalse);
  });

  test('completion events arm the watch and restart the stability window', () async {
    final events = StreamController<TaskEvent>.broadcast();
    var exitCalls = 0;
    final watch = AutoExitWatch(
      isEnabled: () => true,
      loadTasks: () async => [autoExitTask(id: 'first'), autoExitTask(id: 'follow-up')],
      exit: () async => exitCalls++,
      pollInterval: _slowPoll,
    );
    addTearDown(() async {
      watch.stop();
      await events.close();
    });
    watch.start(events.stream);

    events.add(const TaskEvent(type: TaskEventType.done, taskId: 'first', name: 'first.bin'));
    await Future<void>.delayed(Duration.zero);
    expect(watch.policy.armed, isTrue);

    await watch.check();
    await watch.check();
    expect(exitCalls, 0);
    expect(watch.policy.settledPolls, 2);

    events.add(const TaskEvent(type: TaskEventType.done, taskId: 'follow-up', name: 'follow-up.bin'));
    await Future<void>.delayed(Duration.zero);
    expect(watch.policy.settledPolls, 0);

    await watch.check();
    await watch.check();
    expect(exitCalls, 0);
    await watch.check();
    expect(exitCalls, 1);
    expect(watch.triggered, isTrue);

    await watch.check();
    await watch.check();
    expect(exitCalls, 1);
  });

  test('a new task created during the stability window prevents exit', () async {
    final done = autoExitTask(id: 'first');
    final runningFollowUp = autoExitTask(id: 'follow-up', status: 'running');
    final settledFollowUp = autoExitTask(id: 'follow-up');
    var tasks = <api.Task>[done];
    var exitCalls = 0;
    final watch = AutoExitWatch(
      isEnabled: () => true,
      loadTasks: () async => List.of(tasks),
      exit: () async => exitCalls++,
      pollInterval: _slowPoll,
    );
    watch.policy.noteTaskDone();

    await watch.check();
    await watch.check();
    expect(watch.policy.settledPolls, 2);

    tasks = [done, runningFollowUp];
    await watch.check();
    expect(exitCalls, 0);
    expect(watch.policy.settledPolls, 0);

    tasks = [done, settledFollowUp];
    await watch.check();
    await watch.check();
    expect(exitCalls, 0);
    await watch.check();
    expect(exitCalls, 1);
  });

  test('disabling the setting resets the watch and re-enabling waits for a fresh completion', () async {
    var enabled = true;
    var tasks = <api.Task>[autoExitTask(id: 'running', status: 'running')];
    var exitCalls = 0;
    final watch = AutoExitWatch(
      isEnabled: () => enabled,
      loadTasks: () async => List.of(tasks),
      exit: () async => exitCalls++,
      pollInterval: _slowPoll,
    );

    await watch.check();
    expect(watch.policy.armed, isTrue);

    enabled = false;
    await watch.check();
    expect(watch.policy.armed, isFalse);
    expect(watch.policy.settledPolls, 0);

    enabled = true;
    tasks = [autoExitTask(id: 'done')];
    for (var i = 0; i < 5; i++) {
      await watch.check();
    }
    expect(exitCalls, 0);
    expect(watch.triggered, isFalse);

    watch.policy.noteTaskDone();
    for (var i = 0; i < AutoExitPolicy.defaultRequiredSettledPolls; i++) {
      await watch.check();
    }
    expect(exitCalls, 1);
  });

  test('exit failure is logged and retried on a later poll', () async {
    final warnings = <_Warning>[];
    var attempts = 0;
    final watch = AutoExitWatch(
      isEnabled: () => true,
      loadTasks: () async => [autoExitTask()],
      exit: () async {
        attempts++;
        if (attempts == 1) throw StateError('destroy failed');
      },
      logWarning: (message, error, stackTrace) => warnings.add(_Warning(message, error, stackTrace)),
      pollInterval: _slowPoll,
    );
    watch.policy.noteTaskDone();

    for (var i = 0; i < 3; i++) {
      await watch.check();
    }
    expect(attempts, 1);
    expect(watch.triggered, isFalse);
    expect(warnings, hasLength(1));
    expect(warnings.single.message, 'auto exit failed');
    expect(warnings.single.error, isA<StateError>());

    await watch.check();
    expect(attempts, 2);
    expect(watch.triggered, isTrue);

    await watch.check();
    expect(attempts, 2);
  });

  test('task loading failure is logged and keeps the app open', () async {
    final warnings = <_Warning>[];
    var exitCalls = 0;
    final watch = AutoExitWatch(
      isEnabled: () => true,
      loadTasks: () async => throw StateError('backend offline'),
      exit: () async => exitCalls++,
      logWarning: (message, error, stackTrace) => warnings.add(_Warning(message, error, stackTrace)),
      pollInterval: _slowPoll,
    );
    watch.policy.noteTaskDone();

    await watch.check();

    expect(exitCalls, 0);
    expect(watch.triggered, isFalse);
    expect(warnings, hasLength(1));
    expect(warnings.single.message, 'auto exit task check failed');
    expect(warnings.single.error, isA<StateError>());
  });

  test('stopping the watch prevents an in-flight check from exiting', () async {
    final loadCompleter = Completer<List<api.Task>>();
    var exitCalls = 0;
    final watch = AutoExitWatch(
      isEnabled: () => true,
      loadTasks: () => loadCompleter.future,
      exit: () async => exitCalls++,
      pollInterval: _slowPoll,
    );
    watch.policy.noteTaskDone();

    final pending = watch.check();
    watch.stop();
    loadCompleter.complete([autoExitTask()]);
    await pending;

    expect(exitCalls, 0);
    expect(watch.triggered, isFalse);
  });
}
