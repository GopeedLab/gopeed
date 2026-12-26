import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/api/model/downloader_config.dart';
import 'package:gopeed/api/model/meta.dart';
import 'package:gopeed/api/model/options.dart';
import 'package:gopeed/api/model/request.dart';
import 'package:gopeed/api/model/task.dart' as api_task;
import 'package:gopeed/app/application/app_auto_shutdown_controller.dart';
import 'package:gopeed/app/application/app_runtime_controller.dart';
import 'package:gopeed/core/common/api_server_state.dart';
import 'package:gopeed/core/common/start_config.dart';
import 'package:gopeed/core/common/task_event.dart';
import 'package:gopeed/util/log_util.dart';

void main() {
  // The runtime controller normally does this in its own build(); the test
  // replaces that controller, so the global logger has to be set up here.
  setUpAll(initLogger);

  late StreamController<TaskEvent> events;

  setUp(() {
    events = StreamController<TaskEvent>.broadcast();
  });

  tearDown(() async {
    await events.close();
  });

  _TestAutoShutdownController newController({
    Stream<TaskEvent>? eventStream,
    List<TaskActivity> activities = const [],
    int maxPollAttempts = 1200,
    Duration settleDelay = Duration.zero,
  }) {
    return _TestAutoShutdownController(
      eventStream ?? events.stream,
      [...activities],
      maxPollAttempts: maxPollAttempts,
      settleDelay: settleDelay,
    );
  }

  Future<_Harness> start({
    bool enabled = false,
    List<TaskActivity> activities = const [],
    int maxPollAttempts = 1200,
    Duration settleDelay = Duration.zero,
    _MutableRuntimeController? runtime,
  }) async {
    final controller = newController(
      activities: activities,
      maxPollAttempts: maxPollAttempts,
      settleDelay: settleDelay,
    );
    final container = ProviderContainer(
      overrides: [
        if (runtime != null) appRuntimeControllerProvider.overrideWith(() => runtime),
        appAutoShutdownControllerProvider.overrideWith(() => controller),
      ],
    );
    addTearDown(container.dispose);
    if (runtime != null) {
      await container.read(appRuntimeControllerProvider.future);
    }
    container.read(autoShutdownSessionProvider.notifier).setEnabled(enabled);
    container.read(appAutoShutdownControllerProvider);
    return _Harness(controller, container);
  }

  /// Polls instead of sleeping a fixed span, so the cases do not depend on how
  /// fast the CI machine happens to schedule timers.
  Future<void> waitFor(bool Function() condition, {String? reason}) async {
    for (var attempt = 0; attempt < 500; attempt++) {
      if (condition()) return;
      await Future<void>.delayed(const Duration(milliseconds: 1));
    }
    fail(reason ?? 'condition was never met');
  }

  /// Used only for the "nothing happened" assertions, where there is no
  /// positive signal to wait for.
  Future<void> quiet() => Future<void>.delayed(const Duration(milliseconds: 30));

  group('shutdown trigger', () {
    test('stays out of the way while the switch is off', () async {
      final harness = await start(enabled: false);

      events.add(const TaskEvent(type: TaskEventType.done, taskId: '1', name: 'archive.zip'));
      await quiet();

      expect(harness.controller.samples, 0);
      expect(harness.controller.exitCount, 0);
    });

    test('exits after the last task finishes', () async {
      final harness = await start(enabled: true);

      events.add(const TaskEvent(type: TaskEventType.done, taskId: '1', name: 'archive.zip'));
      await waitFor(() => harness.controller.exitCount == 1);

      expect(harness.controller.samples, 1);
    });

    test('exits only once when several terminal events arrive', () async {
      final harness = await start(enabled: true);

      events
        ..add(const TaskEvent(type: TaskEventType.done, taskId: '1', name: 'a.zip'))
        ..add(const TaskEvent(type: TaskEventType.done, taskId: '2', name: 'b.zip'))
        ..add(const TaskEvent(type: TaskEventType.done, taskId: '3', name: 'c.zip'));
      await waitFor(() => harness.controller.exitCount >= 1);
      await quiet();

      expect(harness.controller.exitCount, 1);
    });

    test('keeps the app open when the last task fails', () async {
      final harness = await start(enabled: true);

      events.add(const TaskEvent(type: TaskEventType.error, taskId: '1', name: 'archive.zip', error: '404'));
      await waitFor(() => harness.controller.samples == 1);
      await quiet();

      expect(harness.controller.exitCount, 0);
    });

    test('a later successful task still exits after a failed one', () async {
      final harness = await start(enabled: true);

      events.add(const TaskEvent(type: TaskEventType.error, taskId: '1', name: 'a.zip', error: '404'));
      await waitFor(() => harness.controller.samples == 1);
      events.add(const TaskEvent(type: TaskEventType.done, taskId: '2', name: 'b.zip'));
      await waitFor(() => harness.controller.exitCount == 1);

      expect(harness.controller.exitCount, 1);
    });

    test('keeps the app open while another task is still downloading', () async {
      final harness = await start(
        enabled: true,
        activities: const [TaskActivity(activeTasks: 1, pendingExtractions: 0)],
      );

      events.add(const TaskEvent(type: TaskEventType.done, taskId: '1', name: 'archive.zip'));
      await waitFor(() => harness.controller.samples == 1);
      await quiet();

      expect(harness.controller.exitCount, 0);
    });

    test('waits for the extraction started by the finished download', () async {
      final harness = await start(
        enabled: true,
        activities: const [
          TaskActivity(activeTasks: 0, pendingExtractions: 1),
          TaskActivity(activeTasks: 0, pendingExtractions: 0),
        ],
      );

      events.add(const TaskEvent(type: TaskEventType.done, taskId: '1', name: 'archive.rar'));
      await waitFor(() => harness.controller.exitCount == 1);

      expect(harness.controller.samples, 2);
    });

    test('gives up instead of interrupting a stuck extraction', () async {
      final harness = await start(
        enabled: true,
        maxPollAttempts: 2,
        activities: List.filled(10, const TaskActivity(activeTasks: 0, pendingExtractions: 1)),
      );

      events.add(const TaskEvent(type: TaskEventType.done, taskId: '1', name: 'archive.rar'));
      await waitFor(() => harness.controller.samples == 3);
      await quiet();

      expect(harness.controller.samples, 3);
      expect(harness.controller.exitCount, 0);
    });

    test('a fresh watch does not inherit the extraction budget of the previous one', () async {
      final harness = await start(
        enabled: true,
        maxPollAttempts: 2,
        activities: List.filled(3, const TaskActivity(activeTasks: 0, pendingExtractions: 1)),
      );

      // The first run burns the whole budget and gives up without exiting.
      events.add(const TaskEvent(type: TaskEventType.done, taskId: '1', name: 'archive.rar'));
      await waitFor(() => harness.controller.samples == 3);
      await quiet();
      expect(harness.controller.exitCount, 0);

      // Turning the switch off and back on rebuilds the controller; the new run
      // must get a full budget again, otherwise one slow extraction disables the
      // feature for the rest of the session.
      harness.container.read(autoShutdownSessionProvider.notifier).setEnabled(false);
      harness.container.read(appAutoShutdownControllerProvider);
      harness.container.read(autoShutdownSessionProvider.notifier).setEnabled(true);
      harness.container.read(appAutoShutdownControllerProvider);
      harness.controller.samples = 0;
      harness.controller.activities
        ..clear()
        ..addAll(const [
          TaskActivity(activeTasks: 0, pendingExtractions: 1),
          TaskActivity(activeTasks: 0, pendingExtractions: 0),
        ]);

      events.add(const TaskEvent(type: TaskEventType.done, taskId: '2', name: 'other.rar'));
      await waitFor(() => harness.controller.exitCount == 1);

      expect(harness.controller.exitCount, 1);
    });
  });

  group('session scope', () {
    test('the switch is off by default on a fresh launch', () {
      final container = ProviderContainer();
      addTearDown(container.dispose);

      expect(container.read(autoShutdownSessionProvider), isFalse);
    });

    test('switch survives unrelated configuration changes and keeps a pending check', () async {
      final runtime = _MutableRuntimeController();
      final harness = await start(
        enabled: true,
        settleDelay: const Duration(milliseconds: 80),
        runtime: runtime,
      );

      // A shutdown check is now pending while an unrelated config edit lands.
      events.add(const TaskEvent(type: TaskEventType.done, taskId: '1', name: 'archive.zip'));
      runtime.pushConfig((config) => config.maxRunning = 3);
      await quiet();

      expect(harness.container.read(autoShutdownSessionProvider), isTrue);
      expect(harness.controller.exitCount, 0, reason: 'the pending check must not be cancelled and rerun early');

      await waitFor(() => harness.controller.exitCount == 1);
      expect(harness.container.read(autoShutdownSessionProvider), isTrue);
    });

    test('turning the switch off manually stops watching and resets state', () async {
      final harness = await start(enabled: true);

      harness.container.read(autoShutdownSessionProvider.notifier).setEnabled(false);
      expect(harness.container.read(autoShutdownSessionProvider), isFalse);

      events.add(const TaskEvent(type: TaskEventType.done, taskId: '1', name: 'archive.zip'));
      await quiet();

      expect(harness.controller.samples, 0);
      expect(harness.controller.exitCount, 0);
    });

    test('resets after a previous session ended by auto-quit', () async {
      final firstEvents = StreamController<TaskEvent>.broadcast();
      final firstController = newController(eventStream: firstEvents.stream);
      final first = ProviderContainer(
        overrides: [appAutoShutdownControllerProvider.overrideWith(() => firstController)],
      );
      first.read(autoShutdownSessionProvider.notifier).setEnabled(true);
      first.read(appAutoShutdownControllerProvider);

      firstEvents.add(const TaskEvent(type: TaskEventType.done, taskId: '1', name: 'overnight.iso'));
      await waitFor(() => firstController.exitCount == 1);
      first.dispose();
      await firstEvents.close();

      final secondEvents = StreamController<TaskEvent>.broadcast();
      final secondController = newController(eventStream: secondEvents.stream);
      final second = ProviderContainer(
        overrides: [appAutoShutdownControllerProvider.overrideWith(() => secondController)],
      );
      addTearDown(() async {
        second.dispose();
        await secondEvents.close();
      });
      second.read(appAutoShutdownControllerProvider);

      expect(second.read(autoShutdownSessionProvider), isFalse);
      secondEvents.add(const TaskEvent(type: TaskEventType.done, taskId: '2', name: 'small.zip'));
      await quiet();

      expect(secondController.samples, 0);
      expect(secondController.exitCount, 0);
    });

    test('a fresh session after manual exit does not quit until enabled again', () async {
      final firstEvents = StreamController<TaskEvent>.broadcast();
      final first = ProviderContainer();
      first.read(autoShutdownSessionProvider.notifier).setEnabled(true);
      // Manual exit without any auto-quit having happened.
      first.dispose();
      await firstEvents.close();

      final secondEvents = StreamController<TaskEvent>.broadcast();
      final secondController = newController(eventStream: secondEvents.stream);
      final second = ProviderContainer(
        overrides: [appAutoShutdownControllerProvider.overrideWith(() => secondController)],
      );
      addTearDown(() async {
        second.dispose();
        await secondEvents.close();
      });
      second.read(appAutoShutdownControllerProvider);

      expect(second.read(autoShutdownSessionProvider), isFalse);
      secondEvents.add(const TaskEvent(type: TaskEventType.done, taskId: '3', name: 'small.zip'));
      await quiet();
      expect(secondController.exitCount, 0);

      // Only enabling the switch in this new session arms it again.
      second.read(autoShutdownSessionProvider.notifier).setEnabled(true);
      second.read(appAutoShutdownControllerProvider);
      secondEvents.add(const TaskEvent(type: TaskEventType.done, taskId: '4', name: 'next.zip'));
      await waitFor(() => secondController.exitCount == 1);
      expect(secondController.exitCount, 1);
    });
  });

  group('TaskActivity.of', () {
    test('counts a downloading task as active', () {
      final activity = TaskActivity.of([_task(status: api_task.Status.running), _task(status: api_task.Status.wait)]);

      expect(activity.activeTasks, 2);
    });

    test('ignores a paused task, it never finishes on its own', () {
      final activity = TaskActivity.of([_task(status: api_task.Status.pause)]);

      expect(activity.activeTasks, 0);
    });

    test('counts a seeding torrent as active, the backend keeps it at done', () {
      final activity = TaskActivity.of([_task(status: api_task.Status.done, uploading: true)]);

      expect(activity.activeTasks, 1);
    });

    test('ignores a paused torrent that was seeding', () {
      final activity = TaskActivity.of([_task(status: api_task.Status.pause, uploading: true)]);

      expect(activity.activeTasks, 0);
    });

    test('ignores a finished task that is only kept around for its file', () {
      final activity = TaskActivity.of([_task(status: api_task.Status.done)]);

      expect(activity.activeTasks, 0);
    });

    test('blocks the exit while an archive is queued, extracting or waiting for parts', () {
      final activity = TaskActivity.of([
        _task(extractStatus: api_task.ExtractStatus.queued),
        _task(extractStatus: api_task.ExtractStatus.extracting),
        _task(extractStatus: api_task.ExtractStatus.waitingParts),
      ]);

      expect(activity.pendingExtractions, 3);
    });

    test('lets the exit go once the extraction finished or failed', () {
      final activity = TaskActivity.of([
        _task(extractStatus: api_task.ExtractStatus.done),
        _task(extractStatus: api_task.ExtractStatus.error),
        _task(),
      ]);

      expect(activity.pendingExtractions, 0);
    });
  });
}

api_task.Task _task({
  api_task.Status status = api_task.Status.done,
  bool uploading = false,
  api_task.ExtractStatus extractStatus = api_task.ExtractStatus.none,
}) {
  final timestamp = DateTime(2026, 1, 1);
  return api_task.Task(
    id: 'task',
    name: 'file',
    meta: Meta(req: Request(url: 'https://example.com/file'), opts: Options()),
    status: status,
    uploading: uploading,
    progress: api_task.Progress(
      used: 0,
      speed: 0,
      downloaded: 0,
      uploadSpeed: 0,
      uploaded: 0,
      extractStatus: extractStatus,
    ),
    createdAt: timestamp,
    updatedAt: timestamp,
  );
}

class _Harness {
  _Harness(this.controller, this.container);

  final _TestAutoShutdownController controller;
  final ProviderContainer container;
}

class _TestAutoShutdownController extends AppAutoShutdownController {
  _TestAutoShutdownController(
    this.taskEvents,
    this.activities, {
    this.maxPollAttempts = 1200,
    Duration settleDelay = Duration.zero,
  }) : _settleDelay = settleDelay;

  @override
  final Stream<TaskEvent> taskEvents;

  final Duration _settleDelay;

  /// Sampled results handed out in order; an exhausted list reads as idle.
  final List<TaskActivity> activities;

  @override
  final int maxPollAttempts;

  int samples = 0;
  int exitCount = 0;

  @override
  Duration get settleDelay => _settleDelay;

  @override
  Duration get pollInterval => Duration.zero;

  @override
  Future<TaskActivity> readActivity() async {
    final index = samples++;
    return index < activities.length ? activities[index] : const TaskActivity(activeTasks: 0, pendingExtractions: 0);
  }

  /// Only the exit itself is replaced. Everything around it - the re-entry
  /// guard, the subscription cancel and the timer cancel - runs for real.
  @override
  Future<void> exitApp() async {
    exitCount++;
  }
}

class _MutableRuntimeController extends AppRuntimeController {
  @override
  Future<AppRuntimeState> build() async => _state(DownloaderConfig());

  void pushConfig(void Function(DownloaderConfig config) mutate) {
    final next = DownloaderConfig.fromJson(state.requireValue.downloaderConfig.toJson());
    mutate(next);
    state = AsyncData(_state(next));
  }

  AppRuntimeState _state(DownloaderConfig config) => AppRuntimeState(
    startConfig: StartConfig(),
    apiServerState: ApiServerState.fromJson({}),
    downloaderConfig: config,
  );
}
