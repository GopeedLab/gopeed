import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/api/model/task.dart' as api_task;
import 'package:gopeed/features/tasks/domain/task_record.dart';
import 'package:gopeed/features/tasks/presentation/widgets/task_drawer.dart';
import 'package:gopeed/shared/theme/app_theme.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

void main() {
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
