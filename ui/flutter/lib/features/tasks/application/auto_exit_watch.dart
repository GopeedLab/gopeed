import 'dart:async';

import '../../../api/model/task.dart' as api;
import '../../../core/common/task_event.dart';
import '../domain/auto_exit_policy.dart';

typedef AutoExitWarningLogger = void Function(String message, Object? error, StackTrace? stackTrace);

/// Desktop wiring for [AutoExitPolicy].
///
/// [start] subscribes to task completion events and polls the task list on
/// [pollInterval]; [check] asks the policy whether enough consecutive settled
/// polls have passed and then invokes [exit] at most once per successful exit.
class AutoExitWatch {
  AutoExitWatch({
    required this.isEnabled,
    required this.loadTasks,
    required this.exit,
    AutoExitPolicy? policy,
    this.logWarning,
    this.pollInterval = const Duration(seconds: 1),
  }) : policy = policy ?? AutoExitPolicy();

  final bool Function() isEnabled;
  final Future<List<api.Task>> Function() loadTasks;
  final Future<void> Function() exit;
  final AutoExitWarningLogger? logWarning;
  final Duration pollInterval;
  final AutoExitPolicy policy;

  StreamSubscription<TaskEvent>? _taskSubscription;
  Timer? _timer;
  bool _checking = false;
  bool _triggered = false;
  bool _stopped = false;

  bool get triggered => _triggered;

  bool get stopped => _stopped;

  void start(Stream<TaskEvent> events) {
    stop();
    _stopped = false;
    _taskSubscription = events.listen((event) {
      if (event.type == TaskEventType.done) {
        policy.noteTaskDone();
      }
    });
    _timer = Timer.periodic(pollInterval, (_) => unawaited(check()));
  }

  void stop() {
    _stopped = true;
    _timer?.cancel();
    _timer = null;
    final subscription = _taskSubscription;
    _taskSubscription = null;
    if (subscription != null) unawaited(subscription.cancel());
  }

  Future<void> check() async {
    if (_triggered || _checking || _stopped) return;
    if (!isEnabled()) {
      policy.reset();
      return;
    }
    _checking = true;
    try {
      final tasks = await loadTasks();
      if (_stopped || _triggered) return;
      if (!isEnabled()) {
        policy.reset();
        return;
      }
      if (!policy.shouldAutoExit(enabled: true, tasks: tasks)) return;
      _triggered = true;
      try {
        await exit();
      } catch (error, stackTrace) {
        _triggered = false;
        _warn('auto exit failed', error, stackTrace);
      }
    } catch (error, stackTrace) {
      _warn('auto exit task check failed', error, stackTrace);
    } finally {
      _checking = false;
    }
  }

  void _warn(String message, Object error, StackTrace stackTrace) {
    logWarning?.call(message, error, stackTrace);
  }
}
