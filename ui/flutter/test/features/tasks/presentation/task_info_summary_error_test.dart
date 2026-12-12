import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/api/model/task.dart' show TaskError;
import 'package:gopeed/features/tasks/domain/task_record.dart';
import 'package:gopeed/features/tasks/presentation/task_record_localizations.dart';
import 'package:gopeed/features/tasks/presentation/widgets/task_info_summary.dart';
import 'package:gopeed/l10n/l10n.dart';
import 'package:gopeed/shared/theme/app_theme.dart';
import 'package:gopeed/shared/widgets/app_copy_icon_button.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

TaskRecord _task({String id = 'task-1', TaskError? error, TaskStatus status = TaskStatus.failed}) => TaskRecord(
  id: id,
  name: 'ubuntu.iso',
  status: status,
  error: error,
  downloaded: '0 B',
  url: 'https://example.com/ubuntu.iso',
  storagePath: '/tmp/ubuntu.iso',
  files: const [],
  uploading: false,
);

Future<void> _pump(WidgetTester tester, TaskRecord task) async {
  tester.view.physicalSize = const Size(390, 800);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
  await tester.pumpWidget(
    shad.ShadcnApp(
      theme: AppTheme.dark(),
      materialTheme: AppTheme.materialDark(),
      home: shad.Scaffold(child: TaskInfoSummary(task: task)),
    ),
  );
  await tester.pump();
}

void main() {
  const forbidden = TaskError(code: 'http_403', detail: 'request to upstream failed with status 403');

  testWidgets('a failed task shows the HTTP code and expands its copyable detail on demand', (tester) async {
    await _pump(tester, _task(error: forbidden));

    expect(find.text('Error'), findsOneWidget);
    expect(find.text('HTTP 403'), findsOneWidget);
    expect(find.text(forbidden.detail), findsNothing);
    await tester.tap(find.text('HTTP 403'));
    await tester.pumpAndSettle();
    expect(find.text(forbidden.detail), findsOneWidget);
    expect(tester.widget<AppCopyIconButton>(find.byType(AppCopyIconButton)).text, forbidden.detail);
    await tester.tap(find.text('HTTP 403'));
    await tester.pumpAndSettle();
    expect(find.text(forbidden.detail), findsNothing);
  });

  testWidgets('a failed task keeps detail open across polling but not across tasks', (tester) async {
    TaskRecord refreshed(String id) => _task(
      id: id,
      error: TaskError(code: 'unknown', detail: '530 Login incorrect'),
    );
    await _pump(tester, refreshed('one'));
    await tester.tap(find.text('Task failed'));
    await tester.pumpAndSettle();
    await _pump(tester, refreshed('one'));
    expect(find.text('530 Login incorrect'), findsOneWidget);
    await _pump(tester, refreshed('two'));
    expect(find.text('530 Login incorrect'), findsNothing);
  });

  testWidgets('a failed task without detail has no disclosure button', (tester) async {
    await _pump(
      tester,
      _task(
        error: const TaskError(code: 'http_404', detail: '   '),
      ),
    );
    expect(find.text('HTTP 404'), findsOneWidget);
    expect(find.byIcon(shad.LucideIcons.chevronDown), findsNothing);
  });

  testWidgets('a failed task shows a short network message', (tester) async {
    const failure = TaskError(code: 'network_error', detail: 'dial tcp: connection refused');
    await _pump(tester, _task(error: failure));

    expect(find.text('Connection failed'), findsOneWidget);
    expect(find.text(failure.detail), findsNothing);
  });

  test('failure codes are localized in Chinese', () {
    const messages = {
      'network_error': '连接失败',
      'http_403': 'HTTP 403',
      'http_404': 'HTTP 404',
      'http_500': 'HTTP 500',
      'http_418': 'HTTP 418',
      'disk_full': '磁盘空间不足',
      'unknown': '任务失败',
      'http_404x': '任务失败',
      'future_code': '任务失败',
    };
    final l10n = lookupAppLocalizations(const Locale('zh'));
    for (final entry in messages.entries) {
      final task = _task(
        error: TaskError(code: entry.key, detail: 'technical error'),
      );
      expect(task.localizedFailure(l10n), entry.value, reason: entry.key);
    }
  });

  testWidgets('a failed task without a recorded reason shows no empty row', (tester) async {
    await _pump(tester, _task());

    expect(find.text('Error'), findsNothing);
  });

  for (final status in [TaskStatus.downloading, TaskStatus.paused, TaskStatus.completed]) {
    testWidgets('a ${status.name} task hides the previous failure', (tester) async {
      await _pump(tester, _task(error: forbidden, status: status));

      expect(find.text('Error'), findsNothing);
      expect(find.textContaining('HTTP 403'), findsNothing);
    });
  }
}
