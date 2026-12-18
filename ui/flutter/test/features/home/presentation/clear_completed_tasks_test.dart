import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:gopeed/api/model/downloader_config.dart';
import 'package:gopeed/api/model/task.dart' as api;
import 'package:gopeed/app/application/app_runtime_controller.dart';
import 'package:gopeed/core/capabilities/app_capabilities.dart';
import 'package:gopeed/core/capabilities/capability_rpc.dart';
import 'package:gopeed/core/capabilities/storage_capability.dart';
import 'package:gopeed/core/common/api_server_state.dart';
import 'package:gopeed/core/common/start_config.dart';
import 'package:gopeed/core/window/app_window_frame.dart';
import 'package:gopeed/features/home/presentation/pages/home_page.dart';
import 'package:gopeed/features/tasks/application/tasks_controller.dart';
import 'package:gopeed/features/tasks/domain/task_record.dart';
import 'package:gopeed/features/tasks/presentation/pages/task_details_page.dart';
import 'package:gopeed/features/tasks/presentation/widgets/task_card/task_card.dart';
import 'package:gopeed/shared/theme/app_theme.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

api.Task apiTask(
  String id, {
  String name = 'file.txt',
  String status = 'done',
  String parentId = '',
  String? groupId,
}) => api.Task.fromJson({
  'id': id,
  'name': name,
  if (parentId.isNotEmpty) 'parentId': parentId,
  if (groupId != null)
    'group': {'id': groupId, 'name': 'bundle', 'path': '/downloads/bundle', 'createdAt': '2026-01-01T00:00:00Z'},
  'protocol': 'http',
  'status': status,
  'uploading': false,
  'createdAt': '2026-01-01T00:00:00Z',
  'updatedAt': '2026-01-01T00:00:00Z',
  'meta': {
    'req': {'url': 'https://example.com/$id'},
    'opts': {'path': '/downloads', 'name': name, 'size': 100},
    'res': {
      'name': name,
      'size': 100,
      'files': [
        {'name': name, 'size': 100},
      ],
    },
  },
  'progress': {'used': 0, 'speed': 0, 'downloaded': 100, 'uploaded': 0, 'uploadSpeed': 0},
});

class _ClearTasksController extends TasksController {
  _ClearTasksController(this.apiTasks);

  List<api.Task> apiTasks;
  final deleteCalls = <({List<String> ids, bool force})>[];

  TasksState _snapshot() => TasksState(tasks: taskRecordsFromApi(apiTasks));

  @override
  Future<TasksState> build() async => _snapshot();

  @override
  Future<void> deleteSelected(List<String>? ids, {bool force = false}) async {
    final deleted = [...?ids];
    deleteCalls.add((ids: deleted, force: force));
    apiTasks = apiTasks
        .where((task) => !deleted.contains(task.id) && !deleted.contains(task.parentId))
        .toList(growable: false);
    state = AsyncData(_snapshot());
  }
}

class _ClearRuntime extends AppRuntimeController {
  int reloadCount = 0;

  @override
  Future<AppRuntimeState> build() async => AppRuntimeState(
    startConfig: StartConfig(),
    apiServerState: const ApiServerState(
      enabled: false,
      mcpEnabled: false,
      running: false,
      network: '',
      address: '',
      runningPort: 0,
      pendingApply: false,
      lastError: '',
    ),
    downloaderConfig: DownloaderConfig(),
  );

  @override
  Future<void> reloadConfig() async => reloadCount++;
}

Future<void> settle(WidgetTester tester) async {
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 500));
}

const clearButtonKey = ValueKey('tasks-clear-completed-button');
Finder clearButton() => find.byKey(clearButtonKey);
Finder card(String id) => find.byWidgetPredicate((widget) => widget is TaskCard && widget.task.id == id);

Future<({_ClearTasksController controller, _ClearRuntime runtime, List<bool> savedKeep})> showClearHome(
  WidgetTester tester, {
  required List<api.Task> tasks,
  double width = 1100,
  bool lastKeep = true,
}) async {
  tester.view.physicalSize = Size(width, 900);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
  final savedKeep = <bool>[];
  final router = GoRouter(
    routes: [
      GoRoute(path: '/', builder: (_, _) => const HomePage()),
      GoRoute(
        path: '/tasks/:id',
        builder: (_, state) =>
            TaskDetailsPage(taskId: state.pathParameters['id']!, initialTask: state.extra as TaskRecord?),
      ),
    ],
  );
  addTearDown(router.dispose);
  final controller = _ClearTasksController(tasks);
  final runtime = _ClearRuntime();
  final registry = CapabilityRegistry(createAppCapabilityCodecs())
    ..bind(StorageMethods.getLastDeleteTaskKeep, (_) => lastKeep)
    ..bind(StorageMethods.saveLastDeleteTaskKeep, (value) {
      savedKeep.add(value);
      return const RpcUnit();
    });
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        tasksControllerProvider.overrideWith(() => controller),
        appRuntimeControllerProvider.overrideWith(() => runtime),
        appCapabilitiesProvider.overrideWithValue(AppCapabilities(LocalCapabilityInvoker(registry))),
      ],
      child: shad.ShadcnApp.router(
        theme: AppTheme.light(),
        materialTheme: AppTheme.materialLight(),
        builder: (context, child) => AppWindowFrame(child: child!),
        routerConfig: router,
      ),
    ),
  );
  await settle(tester);
  return (controller: controller, runtime: runtime, savedKeep: savedKeep);
}

Future<void> selectFilter(WidgetTester tester, String label) async {
  await tester.tap(find.textContaining(label).first);
  await settle(tester);
}

void main() {
  for (final width in [390.0, 1100.0]) {
    testWidgets('Clear All is shown only on the completed filter with completed tasks at width $width', (tester) async {
      await showClearHome(
        tester,
        width: width,
        tasks: [
          apiTask('done', name: 'done.txt', status: 'done'),
          apiTask('running', name: 'running.txt', status: 'running'),
        ],
      );
      expect(clearButton(), findsNothing);

      await selectFilter(tester, 'Completed');
      expect(clearButton(), findsOneWidget);
      expect(find.text('Clear All'), findsOneWidget);

      await selectFilter(tester, 'Downloading');
      expect(clearButton(), findsNothing);
      expect(tester.takeException(), isNull);
    });

    testWidgets('Clear All is hidden when the completed filter has no tasks at width $width', (tester) async {
      await showClearHome(
        tester,
        width: width,
        tasks: [apiTask('running', name: 'running.txt', status: 'running')],
      );
      await selectFilter(tester, 'Completed');
      expect(clearButton(), findsNothing);
      expect(find.text('Clear All'), findsNothing);
      expect(tester.takeException(), isNull);
    });

    testWidgets('Clear All confirms keeping files and deletes every completed task at width $width', (tester) async {
      final app = await showClearHome(
        tester,
        width: width,
        tasks: [
          apiTask('done-one', name: 'one.txt', status: 'done'),
          apiTask('done-two', name: 'two.txt', status: 'done'),
          apiTask('running', name: 'running.txt', status: 'running'),
        ],
      );
      await selectFilter(tester, 'Completed');
      await tester.tap(clearButton());
      await settle(tester);

      expect(find.byType(shad.AlertDialog), findsOneWidget);
      expect(find.text('Delete 2 tasks?'), findsOneWidget);
      expect(tester.widget<shad.Switch>(find.byKey(const ValueKey('task-delete-files-switch'))).value, isFalse);

      await tester.tap(find.byType(shad.DestructiveButton));
      await settle(tester);
      await settle(tester);

      expect(app.controller.deleteCalls, hasLength(1));
      expect(app.controller.deleteCalls.single.ids, unorderedEquals(['done-one', 'done-two']));
      expect(app.controller.deleteCalls.single.force, isFalse);
      expect(app.savedKeep, [true]);
      expect(app.runtime.reloadCount, 1);
      expect(card('done-one'), findsNothing);
      expect(card('done-two'), findsNothing);
      await selectFilter(tester, 'Downloading');
      expect(card('running'), findsOneWidget);
      await selectFilter(tester, 'Completed');
      expect(clearButton(), findsNothing);
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets('Clear All forwards delete-files when the user disables keeping files', (tester) async {
    final app = await showClearHome(
      tester,
      tasks: [apiTask('done-one', name: 'one.txt', status: 'done')],
      lastKeep: true,
    );
    await selectFilter(tester, 'Completed');
    await tester.tap(clearButton());
    await settle(tester);

    await tester.tap(find.byKey(const ValueKey('task-delete-files-switch')));
    await tester.pump();
    expect(tester.widget<shad.Switch>(find.byKey(const ValueKey('task-delete-files-switch'))).value, isTrue);

    await tester.tap(find.byType(shad.DestructiveButton));
    await settle(tester);
    await settle(tester);

    expect(app.savedKeep, [false]);
    expect(app.controller.deleteCalls.single.ids, ['done-one']);
    expect(app.controller.deleteCalls.single.force, isTrue);
    expect(app.runtime.reloadCount, 1);
    expect(tester.takeException(), isNull);
  });

  testWidgets('cancelling Clear All keeps completed tasks intact', (tester) async {
    final app = await showClearHome(
      tester,
      tasks: [apiTask('done-one', name: 'one.txt', status: 'done')],
    );
    await selectFilter(tester, 'Completed');
    await tester.tap(clearButton());
    await settle(tester);

    await tester.tap(find.text('Cancel'));
    await settle(tester);

    expect(find.byType(shad.AlertDialog), findsNothing);
    expect(app.controller.deleteCalls, isEmpty);
    expect(app.savedKeep, isEmpty);
    expect(app.runtime.reloadCount, 0);
    expect(clearButton(), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('Clear All removes every completed task even when search hides some of them', (tester) async {
    final app = await showClearHome(
      tester,
      tasks: [
        apiTask('done-alpha', name: 'alpha.txt', status: 'done'),
        apiTask('done-beta', name: 'beta.txt', status: 'done'),
      ],
    );
    await selectFilter(tester, 'Completed');
    await tester.enterText(find.byType(EditableText).first, 'alpha');
    await settle(tester);
    expect(card('done-alpha'), findsOneWidget);
    expect(card('done-beta'), findsNothing);

    await tester.tap(clearButton());
    await settle(tester);
    expect(find.text('Delete 2 tasks?'), findsOneWidget);
    await tester.tap(find.byType(shad.DestructiveButton));
    await settle(tester);
    await settle(tester);

    expect(app.controller.deleteCalls.single.ids, unorderedEquals(['done-alpha', 'done-beta']));
    expect(clearButton(), findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('Clear All submits a completed group once instead of orphaning its members', (tester) async {
    final app = await showClearHome(
      tester,
      tasks: [
        apiTask('group-child-1', name: 'first.txt', status: 'done', parentId: 'group', groupId: 'group'),
        apiTask('group-child-2', name: 'second.txt', status: 'done', parentId: 'group', groupId: 'group'),
        apiTask('done-single', name: 'single.txt', status: 'done'),
      ],
    );
    await selectFilter(tester, 'Completed');
    expect(card('group'), findsOneWidget);
    expect(card('done-single'), findsOneWidget);

    await tester.tap(clearButton());
    await settle(tester);
    expect(find.text('Delete 2 tasks?'), findsOneWidget);
    expect(find.text('Affects 3 downloads and 3 files.'), findsOneWidget);
    await tester.tap(find.byType(shad.DestructiveButton));
    await settle(tester);
    await settle(tester);

    expect(app.controller.deleteCalls.single.ids, unorderedEquals(['group', 'done-single']));
    expect(app.controller.deleteCalls.single.ids, isNot(contains('group-child-1')));
    expect(app.controller.deleteCalls.single.ids, isNot(contains('group-child-2')));
    expect(card('group'), findsNothing);
    expect(card('group-child-1'), findsNothing);
    expect(card('done-single'), findsNothing);
    expect(clearButton(), findsNothing);
    expect(tester.takeException(), isNull);
  });
}
