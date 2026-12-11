import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/common/task_event.dart';
import '../../../core/libgopeed_boot.dart';

/// Failure reasons reported by `task.error` events, keyed by task id.
///
/// The reasons live only for the current app session: the backend logs them but
/// does not keep them on the task itself, so after a restart the task list still
/// knows a task failed without knowing why. Showing the reason while it is known
/// is still better than the bare "failed" state, and it costs no API change.
final taskFailureProvider = NotifierProvider<TaskFailureNotifier, Map<String, String>>(
  TaskFailureNotifier.new,
);

/// The task events that report failure reasons.
///
/// Overridden in tests to report a failure without a running backend.
final taskEventStreamProvider = Provider<Stream<TaskEvent>>((ref) {
  try {
    return LibgopeedBoot.instance.taskEvents;
  } catch (_) {
    // A platform without task events (web, tests) simply keeps no reasons.
    return const Stream.empty();
  }
});

/// Applies one task event to [failures].
///
/// `task.error` records the reason, and `task.done` drops it: a task that
/// finished on a later attempt is no longer failing, so a stale reason must not
/// survive the retry. An event without a reason leaves the map untouched instead
/// of replacing a usable message with an empty one.
Map<String, String> applyTaskFailureEvent(Map<String, String> failures, TaskEvent event) {
  final taskId = event.taskId;
  if (taskId.isEmpty) return failures;
  switch (event.type) {
    case TaskEventType.error:
      final reason = event.error?.trim() ?? '';
      if (reason.isEmpty || failures[taskId] == reason) return failures;
      return {...failures, taskId: reason};
    case TaskEventType.done:
      if (!failures.containsKey(taskId)) return failures;
      return {...failures}..remove(taskId);
  }
}

class TaskFailureNotifier extends Notifier<Map<String, String>> {
  @override
  Map<String, String> build() {
    final subscription = ref.watch(taskEventStreamProvider).listen((event) {
      final next = applyTaskFailureEvent(state, event);
      if (!identical(next, state)) {
        state = next;
      }
    });
    ref.onDispose(() => unawaited(subscription.cancel()));
    return const {};
  }

  /// Drops the recorded reason for [taskId], e.g. because the user retried.
  void clear(String taskId) {
    if (!state.containsKey(taskId)) return;
    state = {...state}..remove(taskId);
  }

  void clearAll() {
    if (state.isEmpty) return;
    state = const {};
  }
}
