import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/api/model/task.dart' as api_task;
import 'package:gopeed/features/tasks/domain/task_record.dart';
import 'package:gopeed/features/tasks/presentation/widgets/task_drawer.dart';
import 'package:gopeed/shared/theme/app_theme.dart';
import 'package:gopeed/shared/widgets/app_text_field.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

void main() {
  _registerDetailsEligibilityTests();
  _registerDetailsRejectedRenameTest();

  testWidgets('completed task details expose rename and forward the new name', (tester) async {
    tester.view.physicalSize = const Size(800, 700);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    String? renamed;
    final task = TaskRecord(
      id: 'details-rename',
      name: 'archive.zip',
      status: TaskStatus.completed,
      downloaded: '1 MB',
      url: 'https://example.com/archive.zip',
      storagePath: '/downloads/archive.zip',
      files: const [],
      uploading: false,
      protocol: api_task.Protocol.http,
    );
    await tester.pumpWidget(
      ProviderScope(
        child: shad.ShadcnApp(
          theme: AppTheme.light(),
          materialTheme: AppTheme.materialLight(),
          home: TaskDetailsView(
            task: task,
            mobile: true,
            onOpenStorage: () {},
            onUpdateUrl: (_) async {},
            onRename: (name) async => renamed = name,
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    await tester.tap(find.byKey(const ValueKey('task-details-rename')));
    await tester.pumpAndSettle();
    await tester.enterText(find.byKey(const ValueKey('rename-task-input')), 'renamed.zip');
    await tester.tap(find.byKey(const ValueKey('rename-task-confirm')));
    await tester.pumpAndSettle();
    expect(renamed, 'renamed.zip');
    expect(find.byKey(const ValueKey('rename-task-input')), findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('details hide rename while a task is still downloading', (tester) async {
    tester.view.physicalSize = const Size(800, 700);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final task = TaskRecord(
      id: 'details-downloading',
      name: 'archive.zip',
      status: TaskStatus.downloading,
      downloaded: '1 MB',
      url: 'https://example.com/archive.zip',
      storagePath: '/downloads/archive.zip',
      files: const [],
      uploading: false,
      protocol: api_task.Protocol.http,
    );
    await tester.pumpWidget(
      ProviderScope(
        child: shad.ShadcnApp(
          theme: AppTheme.light(),
          materialTheme: AppTheme.materialLight(),
          home: TaskDetailsView(
            task: task,
            mobile: true,
            onOpenStorage: () {},
            onUpdateUrl: (_) async {},
            onRename: (_) async {},
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.byKey(const ValueKey('task-details-rename')), findsNothing);
    expect(tester.takeException(), isNull);
  });
}

TaskRecord _detailsTask({
  TaskStatus status = TaskStatus.completed,
  api_task.Protocol? protocol = api_task.Protocol.http,
  api_task.ExtractStatus extractStatus = api_task.ExtractStatus.none,
  String parentId = '',
  bool needsPreparation = false,
  bool uploading = false,
  List<TaskFileNode> files = const [],
}) => TaskRecord(
  id: 'details-custom',
  name: 'archive.zip',
  status: status,
  downloaded: '1 MB',
  url: 'https://example.com/archive.zip',
  storagePath: '/downloads/archive.zip',
  files: files,
  uploading: uploading,
  uploadSpeed: uploading ? '0 B/s' : null,
  protocol: protocol,
  extractStatus: extractStatus,
  parentId: parentId,
  needsPreparation: needsPreparation,
);

Future<void> _pumpDetails(
  WidgetTester tester,
  TaskRecord task, {
  Future<void> Function(String name)? onRename,
}) async {
  tester.view.physicalSize = const Size(800, 700);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
  await tester.pumpWidget(
    ProviderScope(
      child: shad.ShadcnApp(
        theme: AppTheme.light(),
        materialTheme: AppTheme.materialLight(),
        home: TaskDetailsView(
          task: task,
          mobile: true,
          onOpenStorage: () {},
          onUpdateUrl: (_) async {},
          onRename: onRename ?? (_) async {},
        ),
      ),
    ),
  );
  await tester.pumpAndSettle();
}

void _registerDetailsEligibilityTests() {
  final cases = <(String, TaskRecord, bool)>[
    ('completed http file', _detailsTask(), true),
    ('failed task', _detailsTask(status: TaskStatus.failed), false),
    ('paused task', _detailsTask(status: TaskStatus.paused), false),
    ('bt single file', _detailsTask(protocol: api_task.Protocol.bt, files: const [TaskFileNode(path: '', name: 'archive.zip', sizeBytes: 1)]), false),
    ('group member', _detailsTask(parentId: 'group'), false),
    ('unprepared task', _detailsTask(needsPreparation: true), false),
    ('uploading task', _detailsTask(uploading: true), false),
    ('queued extraction', _detailsTask(extractStatus: api_task.ExtractStatus.queued), false),
    ('waiting parts extraction', _detailsTask(extractStatus: api_task.ExtractStatus.waitingParts), false),
    ('extracting archive', _detailsTask(extractStatus: api_task.ExtractStatus.extracting), false),
    ('extraction error', _detailsTask(extractStatus: api_task.ExtractStatus.error), false),
    ('completed extraction', _detailsTask(extractStatus: api_task.ExtractStatus.done), true),
  ];
  for (final (label, task, visible) in cases) {
    testWidgets('details rename eligibility: $label', (tester) async {
      await _pumpDetails(tester, task);
      expect(find.byKey(const ValueKey('task-details-rename')), visible ? findsOneWidget : findsNothing);
      expect(tester.takeException(), isNull);
    });
  }
}

void _registerDetailsRejectedRenameTest() {
  testWidgets('details keeps the dialog open when the backend rejects the name', (tester) async {
    await _pumpDetails(
      tester,
      _detailsTask(),
      onRename: (name) async => throw Exception('a file or folder with this name already exists'),
    );
    await tester.tap(find.byKey(const ValueKey('task-details-rename')));
    await tester.pumpAndSettle();
    final input = find.byKey(const ValueKey('rename-task-input'));
    await tester.enterText(input, 'taken.zip');
    await tester.tap(find.byKey(const ValueKey('rename-task-confirm')));
    await tester.pumpAndSettle();
    expect(input, findsOneWidget);
    expect(tester.widget<AppTextField>(input).controller!.text, 'taken.zip');
    expect(find.byKey(const ValueKey('rename-task-error')), findsOneWidget);
    expect(tester.takeException(), isNull);
  });
}
