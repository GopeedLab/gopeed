import '../../../api/model/task.dart' as api;

/// Whether a task is still in the download queue or actively transferring.
bool taskIsActivelyDownloading(api.Task task) {
  return switch (task.status) {
    api.Status.ready || api.Status.running || api.Status.wait => true,
    api.Status.pause || api.Status.error || api.Status.done => false,
  };
}

/// Whether a task still keeps the desktop app open under auto exit.
///
/// Only successfully completed downloads count as finished. Failed and paused
/// tasks are unfinished user work, and uploading/seeding or archive extraction
/// activity keeps the app open even after the download itself is done.
bool taskKeepsAutoExitBlocked(api.Task task) {
  if (task.status != api.Status.done) return true;
  if (task.uploading) return true;
  return switch (task.progress.extractStatus) {
    api.ExtractStatus.none || api.ExtractStatus.done => false,
    api.ExtractStatus.queued ||
    api.ExtractStatus.waitingParts ||
    api.ExtractStatus.extracting ||
    api.ExtractStatus.error => true,
  };
}

/// Whether a non-empty task list has no remaining work to keep the app open.
bool allTasksSettledForAutoExit(List<api.Task> tasks) {
  return tasks.isNotEmpty && tasks.every((task) => !taskKeepsAutoExitBlocked(task));
}

/// Session state for auto exit.
///
/// The app must not exit on startup just because old history is all done, so
/// the policy only fires after it has seen a task become active or complete
/// during the current app session. Disabling the setting clears that state.
///
/// Finishing the last task and a follow-up task can arrive within the same
/// poll interval (for example an auto-torrent follow-up task created right
/// after the .torrent download finishes), so the policy also requires
/// [requiredSettledPolls] consecutive settled polls with no new completion
/// event in between before it asks the app to exit.
class AutoExitPolicy {
  AutoExitPolicy({this.requiredSettledPolls = defaultRequiredSettledPolls}) : assert(requiredSettledPolls > 0);

  static const int defaultRequiredSettledPolls = 3;

  final int requiredSettledPolls;

  bool _armed = false;
  int _settledPolls = 0;

  bool get armed => _armed;

  int get settledPolls => _settledPolls;

  /// Records a task completion observed in this session and restarts the
  /// settled-poll window so a follow-up task has time to show up.
  void noteTaskDone() {
    _armed = true;
    _settledPolls = 0;
  }

  void reset() {
    _armed = false;
    _settledPolls = 0;
  }

  bool shouldAutoExit({required bool enabled, required List<api.Task> tasks}) {
    if (!enabled) {
      reset();
      return false;
    }
    if (tasks.isEmpty) {
      _settledPolls = 0;
      return false;
    }
    if (tasks.any(taskIsActivelyDownloading)) {
      _armed = true;
      _settledPolls = 0;
      return false;
    }
    if (!allTasksSettledForAutoExit(tasks) || !_armed) {
      _settledPolls = 0;
      return false;
    }
    _settledPolls++;
    return _settledPolls >= requiredSettledPolls;
  }
}
