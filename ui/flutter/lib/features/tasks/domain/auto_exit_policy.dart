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
class AutoExitPolicy {
  bool _armed = false;

  bool get armed => _armed;

  void noteTaskDone() {
    _armed = true;
  }

  void reset() {
    _armed = false;
  }

  bool shouldAutoExit({required bool enabled, required List<api.Task> tasks}) {
    if (!enabled) {
      _armed = false;
      return false;
    }
    if (tasks.isEmpty) return false;
    if (tasks.any(taskIsActivelyDownloading)) {
      _armed = true;
      return false;
    }
    if (!allTasksSettledForAutoExit(tasks)) return false;
    return _armed;
  }
}
