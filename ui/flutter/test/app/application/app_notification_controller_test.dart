import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:flutter_local_notifications/flutter_local_notifications.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/api/model/downloader_config.dart';
import 'package:gopeed/api/model/meta.dart';
import 'package:gopeed/api/model/options.dart';
import 'package:gopeed/api/model/request.dart';
import 'package:gopeed/api/model/resource.dart';
import 'package:gopeed/api/model/task.dart' as api_task;
import 'package:gopeed/app/application/app_notification_controller.dart';
import 'package:gopeed/app/application/app_runtime_controller.dart';
import 'package:gopeed/app/application/flatpak_notifications.dart';
import 'package:gopeed/core/common/api_server_state.dart';
import 'package:gopeed/core/common/start_config.dart';
import 'package:gopeed/core/common/task_event.dart';
import 'package:gopeed/util/log_util.dart';
import 'package:gopeed/util/updater.dart';
import 'package:xdg_desktop_portal/xdg_desktop_portal.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  initLogger();
  const channel = MethodChannel('dexterous.com/flutter/local_notifications');
  final calls = <MethodCall>[];
  var permissionGranted = true;
  late StreamController<TaskEvent> events;

  setUp(() {
    debugDefaultTargetPlatformOverride = TargetPlatform.macOS;
    MacOSFlutterLocalNotificationsPlugin.registerWith();
    calls.clear();
    permissionGranted = true;
    events = StreamController<TaskEvent>.broadcast();
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel, (call) async {
      calls.add(call);
      return permissionGranted;
    });
  });

  tearDown(() {
    unawaited(events.close());
    debugDefaultTargetPlatformOverride = null;
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel, null);
  });

  Future<ProviderContainer> start({required bool enabled, FlatpakNotifications? portal}) async {
    final container = ProviderContainer(
      overrides: [
        flatpakNotificationsProvider.overrideWithValue(portal),
        appRuntimeControllerProvider.overrideWith(() => _TestRuntimeController(enabled)),
        appNotificationControllerProvider.overrideWith(() => _TestNotificationController(events.stream)),
      ],
    );
    addTearDown(container.dispose);
    await container.read(appRuntimeControllerProvider.future);
    await container.read(appNotificationControllerProvider.future);
    return container;
  }

  Map<dynamic, dynamic> initialization() => calls.lastWhere((call) => call.method == 'initialize').arguments as Map;

  List<Map<dynamic, dynamic>> shownNotifications() =>
      calls.where((call) => call.method == 'show').map((call) => call.arguments as Map).toList();

  test('only Linux builds on the Flathub channel use the notification portal', () {
    final container = ProviderContainer();
    addTearDown(container.dispose);
    final isFlatpak = Platform.isLinux && Platform.environment.containsKey('FLATPAK_ID');
    final flathubChannel = isFlatpak || const String.fromEnvironment('UPDATE_CHANNEL') == 'linuxFlathub';
    expect(updateChannel == UpdateChannel.linuxFlathub, flathubChannel);
    expect(container.read(flatpakNotificationsProvider) != null, Platform.isLinux && flathubChannel);
  });

  test('Flatpak routes task notifications and clicks through the portal only', () async {
    final client = _PortalClient();
    final portal = FlatpakNotifications(() => client);
    addTearDown(portal.close);
    final container = await start(enabled: true, portal: portal);
    final notifier = container.read(appNotificationControllerProvider.notifier) as _TestNotificationController;
    final notifications = client.notification;

    for (final id in ['single', 'folder']) {
      events.add(TaskEvent(type: TaskEventType.done, taskId: id, name: id));
      await pumpEventQueue();
    }
    events.add(const TaskEvent(type: TaskEventType.error, taskId: 'failed', name: 'failed'));
    await pumpEventQueue();
    expect(calls, isEmpty);
    final sent = notifications.sent;
    expect(sent.map((n) => n.body), ['single', 'folder', 'failed']);
    expect(sent[0].actions, ['open-file', 'open-folder']);
    expect(sent[1].actions, ['open-folder']);
    expect(sent[2].actions, isEmpty);
    notifications.click(sent[1].id, 'open-file'); // Not offered on a folder.
    notifications.click(sent[1].id, 'open-folder');
    notifications.click(sent[0].id, 'open_file'); // Only the portal key is accepted.
    notifications.click(sent[0].id, 'open-file');
    notifications.click(sent[2].id, 'default');
    await pumpEventQueue();
    expect(notifier.openedFiles, ['/downloads/archive.zip']);
    expect(notifier.revealedFolders, ['/downloads/torrent-bundle']);
    expect(notifier.frontedWindow, isTrue);
  });

  test('Flatpak contains a failed send and can still send the next event', () async {
    final client = _PortalClient();
    final portal = FlatpakNotifications(() => client);
    addTearDown(portal.close);
    await start(enabled: true, portal: portal);
    client.notification.fail = true;
    events.add(const TaskEvent(type: TaskEventType.error, taskId: 'a', name: 'first'));
    await pumpEventQueue();
    client.notification.fail = false;
    events.add(const TaskEvent(type: TaskEventType.error, taskId: 'b', name: 'second'));
    await pumpEventQueue();
    expect(client.notification.sent.single.body, 'second');
    expect(calls, isEmpty);
  });

  test('macOS requests alerts and sound when download notifications are enabled at startup', () async {
    await start(enabled: true);

    expect(initialization()['requestAlertPermission'], isTrue);
    expect(initialization()['requestSoundPermission'], isTrue);
    expect(initialization()['requestBadgePermission'], isFalse);
  });

  test('disabled notifications defer authorization until the setting is enabled', () async {
    final container = await start(enabled: false);
    expect(initialization()['requestAlertPermission'], isFalse);
    expect(initialization()['requestSoundPermission'], isFalse);

    final runtime = container.read(appRuntimeControllerProvider.notifier) as _TestRuntimeController;
    runtime.setNotificationsEnabled(true);
    await container.pump();
    await container.read(appNotificationControllerProvider.future);

    expect(initialization()['requestAlertPermission'], isTrue);
    expect(initialization()['requestSoundPermission'], isTrue);

    runtime.setNotificationsEnabled(false);
    await container.pump();
    await container.read(appNotificationControllerProvider.future);
    expect(initialization()['requestAlertPermission'], isFalse);
    expect(initialization()['requestSoundPermission'], isFalse);
  });

  test('denied macOS authorization does not fail notification controller startup', () async {
    permissionGranted = false;
    final container = await start(enabled: true);

    expect(container.read(appNotificationControllerProvider).requireValue.started, isTrue);
  });

  test('notification initialization failure does not fail controller startup', () async {
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel, (call) async {
      calls.add(call);
      if (call.method == 'initialize') {
        throw PlatformException(code: 'dbus-error', message: 'org.freedesktop.Notifications unavailable');
      }
      return permissionGranted;
    });

    final container = await start(enabled: true);

    expect(container.read(appNotificationControllerProvider).requireValue.started, isTrue);
  });

  test('notification show failure is contained and later events still notify', () async {
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger.setMockMethodCallHandler(channel, (call) async {
      calls.add(call);
      if (call.method == 'show') {
        throw PlatformException(code: 'dbus-error', message: 'org.freedesktop.Notifications unavailable');
      }
      return permissionGranted;
    });
    final container = await start(enabled: true);

    events.add(const TaskEvent(type: TaskEventType.done, taskId: 'single', name: 'archive.zip'));
    await pumpEventQueue();
    expect(container.read(appNotificationControllerProvider).requireValue.started, isTrue);
    expect(calls.where((call) => call.method == 'show'), hasLength(1));

    events.add(const TaskEvent(type: TaskEventType.error, taskId: 'single', name: 'failed.zip'));
    await pumpEventQueue();
    expect(calls.where((call) => call.method == 'show'), hasLength(2));
  });

  test('terminal task events notify once after enabling and stop after disabling', () async {
    final container = await start(enabled: false);
    final runtime = container.read(appRuntimeControllerProvider.notifier) as _TestRuntimeController;
    const done = TaskEvent(type: TaskEventType.done, taskId: '1', name: 'archive.zip');
    events.add(done);
    await Future<void>.delayed(Duration.zero);
    expect(calls.where((call) => call.method == 'show'), isEmpty);

    runtime.setNotificationsEnabled(true);
    await container.pump();
    await container.read(appNotificationControllerProvider.future);
    events.add(done);
    events.add(const TaskEvent(type: TaskEventType.error, taskId: '2', name: 'failed.zip'));
    await Future<void>.delayed(Duration.zero);
    final notifications = shownNotifications();
    expect(notifications, hasLength(2));
    expect(notifications.map((call) => call['body']), ['archive.zip', 'failed.zip']);

    runtime.setNotificationsEnabled(false);
    await container.pump();
    await container.read(appNotificationControllerProvider.future);
    events.add(done);
    await Future<void>.delayed(Duration.zero);
    expect(calls.where((call) => call.method == 'show'), hasLength(2));
  });

  test('macOS registers action categories for done task combinations', () async {
    await start(enabled: true);

    final categories = initialization()['notificationCategories'] as List<dynamic>;
    final identifiers = categories.map((category) => (category as Map)['identifier']).toList();
    expect(identifiers, ['taskDoneSingleFile', 'taskDoneFolder']);
    final singleFile = categories.firstWhere((c) => c['identifier'] == 'taskDoneSingleFile') as Map;
    final singleActions = (singleFile['actions'] as List).cast<Map>();
    expect(singleActions.map((action) => action['identifier']), ['open_file', 'open_folder']);
    expect(singleActions.map((action) => action['title']), ['Open File', 'Open Folder']);
  });

  test('a done single-file task resolves an open-file target', () async {
    final container = await start(enabled: true);
    final notifier = container.read(appNotificationControllerProvider.notifier) as _TestNotificationController;

    final target = await notifier.resolveTaskTarget('single');

    expect(target?.path, '/downloads/archive.zip');
    expect(target?.canOpenFile, isTrue);
  });

  test('a folder task never resolves an open-file target', () async {
    final container = await start(enabled: true);
    final notifier = container.read(appNotificationControllerProvider.notifier) as _TestNotificationController;

    final target = await notifier.resolveTaskTarget('folder');

    expect(target?.path, '/downloads/torrent-bundle');
    expect(target?.canOpenFile, isFalse);
  });

  test('a done single-file task notification selects the single-file category and payload path', () async {
    await start(enabled: true);
    events.add(const TaskEvent(type: TaskEventType.done, taskId: 'single', name: 'archive.zip'));
    await Future<void>.delayed(Duration.zero);

    final notifications = shownNotifications();
    expect(notifications, hasLength(1));
    final platformSpecifics = notifications[0]['platformSpecifics'] as Map<dynamic, dynamic>;
    expect(platformSpecifics['categoryIdentifier'], 'taskDoneSingleFile');
    expect(notifications[0]['payload'], '{"path":"/downloads/archive.zip"}');
  });

  test('a done folder task notification selects the folder category', () async {
    await start(enabled: true);
    events.add(const TaskEvent(type: TaskEventType.done, taskId: 'folder', name: 'torrent-bundle'));
    await Future<void>.delayed(Duration.zero);

    final platformSpecifics = shownNotifications()[0]['platformSpecifics'] as Map<dynamic, dynamic>;
    expect(platformSpecifics['categoryIdentifier'], 'taskDoneFolder');
  });

  test('an errored task notification carries no actions at all', () async {
    await start(enabled: true);
    events.add(const TaskEvent(type: TaskEventType.error, taskId: 'single', name: 'archive.zip'));
    await Future<void>.delayed(Duration.zero);

    final notifications = shownNotifications();
    expect(notifications, hasLength(1));
    final platformSpecifics = notifications[0]['platformSpecifics'] as Map<dynamic, dynamic>;
    expect(platformSpecifics['categoryIdentifier'], isNull);
    expect(notifications[0]['payload'], '');
  });

  test('action responses route to file and folder handlers by encoded spec', () async {
    final container = await start(enabled: true);
    final notifier = container.read(appNotificationControllerProvider.notifier) as _TestNotificationController;
    final existingPath = '${Directory.systemTemp.path}/gopeed-notification-test.zip';
    addTearDown(() => File(existingPath).deleteSync());
    File(existingPath).writeAsStringSync('data');

    // Windows style: the action arguments carry the full spec.
    await notifier.handleNotificationResponse(
      NotificationResponse(
        notificationResponseType: NotificationResponseType.selectedNotificationAction,
        actionId: NotificationActionSpec(id: 'open_file', path: existingPath).encode(),
      ),
    );
    expect(notifier.openedFiles, [existingPath]);
    expect(notifier.revealedFolders, isEmpty);
    expect(notifier.frontedWindow, isFalse);

    // macOS/Linux style: stable action key plus the notification payload path.
    await notifier.handleNotificationResponse(
      NotificationResponse(
        notificationResponseType: NotificationResponseType.selectedNotificationAction,
        actionId: 'open_folder',
        payload: '{"path":"$existingPath"}',
      ),
    );
    expect(notifier.revealedFolders, [existingPath]);
    expect(notifier.frontedWindow, isFalse);
  });

  test('folder actions accept an existing BT directory on all desktop payload formats', () async {
    final container = await start(enabled: true);
    final notifier = container.read(appNotificationControllerProvider.notifier) as _TestNotificationController;
    final directory = await Directory.systemTemp.createTemp('gopeed-notification-bt-');
    addTearDown(() => directory.delete(recursive: true));

    for (final windows in [true, false]) {
      await notifier.handleNotificationResponse(
        NotificationResponse(
          notificationResponseType: NotificationResponseType.selectedNotificationAction,
          actionId: windows
              ? NotificationActionSpec(id: 'open_folder', path: directory.path).encode()
              : 'open_folder',
          payload: windows ? null : jsonEncode({'path': directory.path}),
        ),
      );
    }

    expect(notifier.revealedFolders, [directory.path, directory.path]);
    expect(notifier.openedFiles, isEmpty);
    expect(notifier.frontedWindow, isFalse);
  });

  test('missing targets reach shared file operations so reveal can fall back to the parent', () async {
    final container = await start(enabled: true);
    final notifier = container.read(appNotificationControllerProvider.notifier) as _TestNotificationController;
    final directory = await Directory.systemTemp.createTemp('gopeed-notification-parent-');
    addTearDown(() => directory.delete(recursive: true));
    final missingPath = '${directory.path}/removed.zip';

    for (final action in ['open_file', 'open_folder']) {
      await notifier.handleNotificationResponse(
        NotificationResponse(
          notificationResponseType: NotificationResponseType.selectedNotificationAction,
          actionId: NotificationActionSpec(id: action, path: missingPath).encode(),
        ),
      );
    }

    expect(notifier.openedFiles, [missingPath]);
    expect(notifier.revealedFolders, [missingPath]);
    expect(notifier.frontedWindow, isFalse);
  });

  test('a plain notification body click brings the app window to the front', () async {
    final container = await start(enabled: true);
    final notifier = container.read(appNotificationControllerProvider.notifier) as _TestNotificationController;

    await notifier.handleNotificationResponse(
      const NotificationResponse(notificationResponseType: NotificationResponseType.selectedNotification),
    );

    expect(notifier.frontedWindow, isTrue);
    expect(notifier.openedFiles, isEmpty);
    expect(notifier.revealedFolders, isEmpty);
  });
}

api_task.Task _task(String id, {required bool folder}) {
  final task = api_task.Task(
    id: id,
    name: folder ? 'torrent-bundle' : 'archive.zip',
    meta: Meta(
      req: Request(url: 'https://example.com/archive.zip'),
      opts: Options(path: '/downloads'),
    ),
    status: api_task.Status.done,
    uploading: false,
    progress: api_task.Progress(used: 0, speed: 0, downloaded: 1, uploadSpeed: 0, uploaded: 0),
    createdAt: DateTime(2026),
    updatedAt: DateTime(2026),
  );
  task.meta.res = Resource(name: folder ? 'torrent-bundle' : '', files: const []);
  return task;
}

class _TestNotificationController extends AppNotificationController {
  _TestNotificationController(this.taskEvents);

  @override
  final Stream<TaskEvent> taskEvents;

  final tasksById = {
    'single': _task('single', folder: false),
    'folder': _task('folder', folder: true),
  };
  final openedFiles = <String>[];
  final revealedFolders = <String>[];
  var frontedWindow = false;

  @override
  Future<api_task.Task?> findTask(String taskId) async => tasksById[taskId];

  @override
  Future<bool> openTaskFile(String filePath) async {
    openedFiles.add(filePath);
    return true;
  }

  @override
  Future<bool> revealTaskFolder(String filePath) async {
    revealedFolders.add(filePath);
    return true;
  }

  @override
  Future<void> bringWindowToFront() async {
    frontedWindow = true;
  }
}

class _TestRuntimeController extends AppRuntimeController {
  _TestRuntimeController(this.enabled);

  final bool enabled;

  @override
  Future<AppRuntimeState> build() async => _runtime(enabled);

  void setNotificationsEnabled(bool enabled) => state = AsyncData(_runtime(enabled));

  AppRuntimeState _runtime(bool enabled) => AppRuntimeState(
    startConfig: StartConfig(),
    apiServerState: ApiServerState.fromJson({}),
    downloaderConfig: DownloaderConfig()..extra.desktopNotification = enabled,
  );
}

class _PortalClient extends Fake implements XdgDesktopPortalClient {
  @override
  final _NotificationPortal notification = _NotificationPortal();

  @override
  Future<void> close() => notification.events.close();
}

class _NotificationPortal extends Fake implements XdgNotificationPortal {
  final events = StreamController<XdgNotificationActionInvokedEvent>();
  final sent = <({String id, String? body, List<String> actions})>[];
  bool fail = false;

  @override
  Stream<XdgNotificationActionInvokedEvent> get actionInvoked => events.stream;

  void click(String id, String action) => events.add(XdgNotificationActionInvokedEvent(id, action));

  @override
  Future<void> addNotification(
    String id, {
    String? title,
    String? body,
    XdgNotificationIcon? icon,
    XdgNotificationPriority? priority,
    String? defaultAction,
    List<XdgNotificationButton> buttons = const [],
  }) async {
    if (fail) throw StateError('portal unavailable');
    expect(defaultAction, 'default');
    sent.add((id: id, body: body, actions: buttons.map((b) => b.action).toList()));
  }
}
