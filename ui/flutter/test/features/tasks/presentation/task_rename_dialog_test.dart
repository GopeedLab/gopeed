import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/api/model/task.dart' as api_task;
import 'package:gopeed/features/tasks/domain/file_name_validation.dart';
import 'package:gopeed/features/tasks/domain/task_record.dart';
import 'package:gopeed/features/tasks/presentation/widgets/task_rename_dialog.dart';
import 'package:gopeed/shared/theme/app_theme.dart';
import 'package:gopeed/shared/widgets/app_text_field.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

TaskRecord _task({String name = 'report.pdf', bool isFolder = false}) => TaskRecord(
  id: 'rename-task',
  name: name,
  status: TaskStatus.completed,
  downloaded: '1 MB',
  url: 'https://example.com/$name',
  storagePath: '/downloads/$name',
  files: const [],
  uploading: false,
  isFolder: isFolder,
  protocol: api_task.Protocol.http,
);

Future<void> _openDialog(
  WidgetTester tester,
  TaskRecord task, {
  required Future<void> Function(String name) onRename,
  VoidCallback? onOpened,
}) async {
  tester.view.physicalSize = const Size(800, 600);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
  await tester.pumpWidget(
    shad.ShadcnApp(
      theme: AppTheme.light(),
      materialTheme: AppTheme.materialLight(),
      home: Builder(
        builder: (context) => shad.PrimaryButton(
          onPressed: () async {
            onOpened?.call();
            await showTaskRenameDialog(context, task, onRename: onRename);
          },
          child: const Text('Open rename dialog'),
        ),
      ),
    ),
  );
  await tester.tap(find.text('Open rename dialog'));
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('rename dialog selects the file stem and submits the trimmed name', (tester) async {
    String? submitted;
    await _openDialog(tester, _task(), onRename: (name) async => submitted = name);

    final inputFinder = find.byKey(const ValueKey('rename-task-input'));
    expect(inputFinder, findsOneWidget);
    final field = tester.widget<AppTextField>(inputFinder);
    expect(field.controller!.text, 'report.pdf');
    expect(field.controller!.selection, const TextSelection(baseOffset: 0, extentOffset: 6));

    await tester.enterText(inputFinder, '  renamed.pdf  ');
    await tester.tap(find.byKey(const ValueKey('rename-task-confirm')));
    await tester.pumpAndSettle();
    expect(submitted, 'renamed.pdf');
    expect(inputFinder, findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('rename dialog selects the whole name for folders', (tester) async {
    await _openDialog(tester, _task(name: 'Album.v2', isFolder: true), onRename: (_) async {});

    final field = tester.widget<AppTextField>(find.byKey(const ValueKey('rename-task-input')));
    expect(field.controller!.text, 'Album.v2');
    expect(field.controller!.selection, const TextSelection(baseOffset: 0, extentOffset: 8));
  });

  testWidgets('rename dialog validates the common name rules inline', (tester) async {
    var submitted = 0;
    await _openDialog(
      tester,
      _task(name: 'archive.zip'),
      onRename: (_) async => submitted++,
    );

    final inputFinder = find.byKey(const ValueKey('rename-task-input'));
    for (final invalid in [
      '   ',
      '.',
      '..',
      'bad/name.zip',
      r'bad\name.zip',
      'bad:name.zip',
      'bad*name.zip',
      'trailing.',
      'CON',
      'con.txt',
      'NUL',
      'COM1',
      'LPT9.log',
    ]) {
      await tester.enterText(inputFinder, invalid);
      await tester.tap(find.byKey(const ValueKey('rename-task-confirm')));
      await tester.pump();
      expect(find.byKey(const ValueKey('rename-task-error')), findsOneWidget, reason: invalid);
      expect(find.byKey(const ValueKey('rename-task-input')), findsOneWidget, reason: invalid);
      expect(tester.widget<AppTextField>(inputFinder).controller!.text, invalid);
    }
    expect(submitted, 0);
    expect(tester.takeException(), isNull);
  });

  testWidgets('rename dialog keeps the input and shows a localized error on backend rejection', (tester) async {
    final attempts = <String>[];
    await _openDialog(
      tester,
      _task(name: 'archive.zip'),
      onRename: (name) async {
        attempts.add(name);
        if (attempts.length == 1) {
          throw Exception('a file or folder with this name already exists');
        }
      },
    );

    final inputFinder = find.byKey(const ValueKey('rename-task-input'));
    await tester.enterText(inputFinder, 'taken.zip');
    await tester.tap(find.byKey(const ValueKey('rename-task-confirm')));
    await tester.pumpAndSettle();

    expect(attempts, ['taken.zip']);
    expect(find.byKey(const ValueKey('rename-task-input')), findsOneWidget);
    expect(tester.widget<AppTextField>(inputFinder).controller!.text, 'taken.zip');
    expect(find.byKey(const ValueKey('rename-task-error')), findsOneWidget);
    expect(find.text('A file or folder with this name already exists. Choose another name'), findsOneWidget);

    await tester.enterText(inputFinder, 'free.zip');
    await tester.tap(find.byKey(const ValueKey('rename-task-confirm')));
    await tester.pumpAndSettle();
    expect(attempts, ['taken.zip', 'free.zip']);
    expect(inputFinder, findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('rename dialog can be cancelled without calling rename', (tester) async {
    var called = false;
    await _openDialog(
      tester,
      _task(name: 'archive.zip'),
      onRename: (_) async => called = true,
    );
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    expect(called, isFalse);
    expect(find.byKey(const ValueKey('rename-task-input')), findsNothing);
    expect(tester.takeException(), isNull);
  });

  test('common rename validation matches the backend rules', () {
    expect(validateFileName(''), FileNameValidationError.empty);
    expect(validateFileName('   '), FileNameValidationError.empty);
    expect(validateFileName('.'), FileNameValidationError.invalidName);
    expect(validateFileName('..'), FileNameValidationError.invalidName);
    expect(validateFileName('a/b'), FileNameValidationError.pathSeparator);
    expect(validateFileName(r'a\b'), FileNameValidationError.pathSeparator);
    expect(validateFileName('bad:name'), FileNameValidationError.invalidCharacter);
    expect(validateFileName('bad*name'), FileNameValidationError.invalidCharacter);
    expect(validateFileName('trailing.'), FileNameValidationError.trailingDot);
    expect(validateFileName('CON'), FileNameValidationError.reservedDeviceName);
    expect(validateFileName('con.txt'), FileNameValidationError.reservedDeviceName);
    expect(validateFileName('COM1'), FileNameValidationError.reservedDeviceName);
    expect(validateFileName('lpt9.log'), FileNameValidationError.reservedDeviceName);
    expect(validateFileName('Album.v2'), isNull);
    expect(validateFileName('console.txt'), isNull);
    expect(validateFileName('COM10.txt'), isNull);
    expect(validateFileName('  trimmed.txt  '), isNull);
  });
}
