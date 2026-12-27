import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../api/model/task.dart' as api_task;
import '../../core/capabilities/app_capabilities.dart';
import '../../core/common/task_event.dart';
import '../../core/libgopeed_boot.dart';
import '../../util/log_util.dart';
import '../../util/util.dart';
import 'app_platform_controller.dart';

final appAutoShutdownControllerProvider = NotifierProvider<AppAutoShutdownController, void>(
  AppAutoShutdownController.new,
);

final autoShutdownSessionProvider = NotifierProvider<AutoShutdownSessionController, bool>(
  AutoShutdownSessionController.new,
);

/// Holds the auto-quit switch for the current desktop app session only.
///
/// The value is never read from or written to persisted config: every fresh
/// launch starts with the switch off, while settings navigation, unrelated
/// configuration changes and hiding/restoring from the tray leave it untouched
/// until the user turns it off or the app exits.
class AutoShutdownSessionController extends Notifier<bool> {
  @override
  bool build() => false;

  void setEnabled(bool enabled) {
    state = enabled;
  }
}

/// Extraction states that mean the archive is still being unpacked. Quitting
/// while one of them is set loses the extraction, so it blocks the shutdown.
const _pendingExtractStatuses = {
  api_task.ExtractStatus.queued,
  api_task.ExtractStatus.extracting,
  api_task.ExtractStatus.waitingParts,
};

/// One sample of the task list.
class TaskActivity {
  const TaskActivity({required this.activeTasks, required this.pendingExtractions});

  /// Reads a task list into one sample.
  ///
  /// A task counts as active while it downloads (`running` / `wait`) or while a
  /// torrent still seeds. The backend marks a finished BT task as `done` and
  /// leaves `uploading` set for as long as the seed runs, so the status alone
  /// would report an idle queue in the middle of a seed. A paused task is a
  /// deliberate stop that never finishes on its own, so it must not block the
  /// exit; a task paused while seeding is paused, not seeding.
  factory TaskActivity.of(Iterable<api_task.Task> tasks) {
    var activeTasks = 0;
    var pendingExtractions = 0;
    for (final task in tasks) {
      final downloading = task.status == api_task.Status.running || task.status == api_task.Status.wait;
      final seeding = task.uploading && task.status == api_task.Status.done;
      if (downloading || seeding) {
        activeTasks++;
      }
      if (_pendingExtractStatuses.contains(task.progress.extractStatus)) {
        pendingExtractions++;
      }
    }
    return TaskActivity(activeTasks: activeTasks, pendingExtractions: pendingExtractions);
  }

  /// Tasks that are still downloading or seeding.
  final int activeTasks;

  /// Archives that are queued for, or still in, extraction.
  final int pendingExtractions;
}

/// Closes the app once no download is left to finish.
///
/// The controller is driven by terminal task events instead of polling the
/// queue: a done or error event is the only moment the last task can complete.
/// Each event schedules a sample of the task list, and the app exits when that
/// sample finds nothing left to do. It holds no state of its own beyond the
/// pending check, so the switch stays the single source of truth.
class AppAutoShutdownController extends Notifier<void> {
  StreamSubscription<TaskEvent>? _subscription;
  Timer? _timer;
  bool _exiting = false;
  bool _batchEndedWithFailure = false;
  int _pollAttempts = 0;

  @override
  void build() {
    // Only the session switch decides whether the controller listens at all,
    // so an unrelated config save does not drop a pending shutdown check.
    final enabled = ref.watch(autoShutdownSessionProvider);
    ref.onDispose(_stop);
    _stop();
    // A rebuild means the switch was toggled, which starts a fresh watch. Every
    // piece of per-batch state has to be cleared with it: a failure recorded
    // before the switch was turned off must not block the next exit, an exit
    // that was abandoned must not wedge the controller, and an exhausted
    // extraction budget must not carry over to the new run.
    _exiting = false;
    _batchEndedWithFailure = false;
    _pollAttempts = 0;
    // `Util.isDesktop()` is already false on the web, so quitting is never
    // attempted there.
    if (!enabled || !Util.isDesktop()) return;
    _subscription = taskEvents.listen(_onTaskEvent);
  }

  void _onTaskEvent(TaskEvent event) {
    if (_exiting) return;
    if (event.type != TaskEventType.done && event.type != TaskEventType.error) return;
    _batchEndedWithFailure = event.type == TaskEventType.error;
    _pollAttempts = 0;
    _schedule(settleDelay);
  }

  void _schedule(Duration delay) {
    _timer?.cancel();
    _timer = Timer(delay, () => unawaited(_check()));
  }

  Future<void> _check() async {
    _timer = null;
    if (_exiting) return;
    final activity = await _sampleActivity();
    if (activity == null) return;
    if (activity.activeTasks > 0) {
      // Another task is still downloading, its own terminal event re-arms us.
      return;
    }
    if (activity.pendingExtractions > 0) {
      if (_pollAttempts >= maxPollAttempts) {
        logger.w('auto shutdown: extraction did not finish in time, keep the app open');
        return;
      }
      _pollAttempts++;
      _schedule(pollInterval);
      return;
    }
    if (_batchEndedWithFailure) {
      // A batch that ends on a failure keeps the window so the error stays
      // visible; the switch promises a quit once the downloads are done, and a
      // failed one is not done. The flag is cleared by the next successful
      // terminal event, so one failure cannot pin the app open forever.
      logger.i('auto shutdown: the batch ended with a failure, keep the app open');
      return;
    }
    await shutdown();
  }

  /// Reads the task list, reporting a failed sample as null so a broken
  /// backend never turns into an unwanted exit.
  Future<TaskActivity?> _sampleActivity() async {
    try {
      return await readActivity();
    } catch (error, stackTrace) {
      logger.w('auto shutdown: read task activity failed', error, stackTrace);
      return null;
    }
  }

  /// The task list as the queue sees it right now.
  @visibleForTesting
  Future<TaskActivity> readActivity() async {
    final tasks = await ref.read(gopeedServiceProvider).getTasks(api_task.Status.values);
    return TaskActivity.of(tasks);
  }

  /// Exits once, and only once.
  @visibleForTesting
  Future<void> shutdown() async {
    if (_exiting) return;
    _exiting = true;
    _stop();
    logger.i('auto shutdown: all download tasks finished, exiting');
    try {
      await exitApp();
    } catch (error, stackTrace) {
      _exiting = false;
      logger.e('auto shutdown: exit failed', error, stackTrace);
    }
  }

  /// Stops the services and destroys the window, the same path the tray menu
  /// takes. Kept separate from [shutdown] so the tests exercise the guard, the
  /// subscription teardown and the timer cancel instead of replacing all of it.
  @visibleForTesting
  Future<void> exitApp() => ref.read(appPlatformControllerProvider.notifier).exitApp();

  void _stop() {
    unawaited(_subscription?.cancel());
    _subscription = null;
    _timer?.cancel();
    _timer = null;
  }

  @visibleForTesting
  Stream<TaskEvent> get taskEvents => LibgopeedBoot.instance.taskEvents;

  /// Delay after a terminal event, so the backend can queue the follow-up work
  /// it starts once a task is done (extraction, BT task from a .torrent file).
  @visibleForTesting
  Duration get settleDelay => const Duration(seconds: 2);

  /// Re-check interval while an archive is being extracted.
  @visibleForTesting
  Duration get pollInterval => const Duration(seconds: 3);

  /// Upper bound of the extraction wait, about one hour.
  @visibleForTesting
  int get maxPollAttempts => 1200;
}
