import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/api/model/task.dart' as api_task;
import 'package:gopeed/features/tasks/domain/task_record.dart';
import 'package:gopeed/features/tasks/presentation/widgets/task_rename_dialog.dart';
import 'package:gopeed/shared/theme/app_theme.dart';
import 'package:gopeed/shared/widgets/app_text_field.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

TaskRecord _task({String name = 'report.pdf'}) => TaskRecord(
  id: 'rename-task',
  name: name,
  status: TaskStatus.completed,
  downloaded: '1 MB',
  url: 'https://example.com/$name',
  storagePath: '/downloads/$name',
  files: const [],
  uploading: false,
  protocol: api_task.Protocol.http,
);

void main() {
  testWidgets('rename dialog selects the stem and returns the trimmed name', (tester) async {
    tester.view.physicalSize = const Size(800, 600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    String? result;
    await tester.pumpWidget(
      shad.ShadcnApp(
        theme: AppTheme.light(),
        materialTheme: AppTheme.materialLight(),
        home: Builder(
          builder: (context) => shad.PrimaryButton(
            onPressed: () async => result = await showTaskRenameDialog(context, _task()),
            child: const Text('Open rename dialog'),
          ),
        ),
      ),
    );

    await tester.tap(find.text('Open rename dialog'));
    await tester.pumpAndSettle();

    final inputFinder = find.byKey(const ValueKey('rename-task-input'));
    expect(inputFinder, findsOneWidget);
    final field = tester.widget<AppTextField>(inputFinder);
    expect(field.controller!.text, 'report.pdf');
    expect(field.controller!.selection, const TextSelection(baseOffset: 0, extentOffset: 6));

    await tester.enterText(inputFinder, '  renamed.pdf  ');
    await tester.tap(find.byKey(const ValueKey('rename-task-confirm')));
    await tester.pumpAndSettle();
    expect(result, 'renamed.pdf');
    expect(tester.takeException(), isNull);
  });

  testWidgets('rename dialog rejects empty names and path separators and can be cancelled', (tester) async {
    tester.view.physicalSize = const Size(800, 600);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    String? result;
    var completed = false;
    await tester.pumpWidget(
      shad.ShadcnApp(
        theme: AppTheme.light(),
        materialTheme: AppTheme.materialLight(),
        home: Builder(
          builder: (context) => shad.PrimaryButton(
            onPressed: () async {
              result = await showTaskRenameDialog(context, _task(name: 'archive.zip'));
              completed = true;
            },
            child: const Text('Open rename dialog'),
          ),
        ),
      ),
    );

    await tester.tap(find.text('Open rename dialog'));
    await tester.pumpAndSettle();
    final inputFinder = find.byKey(const ValueKey('rename-task-input'));
    for (final invalid in ['   ', 'bad/name.zip', r'bad\name.zip', '..']) {
      await tester.enterText(inputFinder, invalid);
      await tester.tap(find.byKey(const ValueKey('rename-task-confirm')));
      await tester.pump();
      expect(find.byKey(const ValueKey('rename-task-error')), findsOneWidget);
      expect(find.byKey(const ValueKey('rename-task-input')), findsOneWidget);
    }
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    expect(completed, isTrue);
    expect(result, isNull);
    expect(tester.takeException(), isNull);
  });
}
