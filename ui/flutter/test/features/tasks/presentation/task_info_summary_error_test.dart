import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/api/model/task.dart' show TaskError;
import 'package:gopeed/features/tasks/domain/task_record.dart';
import 'package:gopeed/features/tasks/presentation/task_record_localizations.dart';
import 'package:gopeed/features/tasks/presentation/widgets/task_info_summary.dart';
import 'package:gopeed/l10n/l10n.dart';
import 'package:gopeed/shared/theme/app_theme.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

TaskRecord _task({TaskError? error, TaskStatus status = TaskStatus.failed}) => TaskRecord(
  id: 'task-1',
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

  testWidgets('a failed task shows a short localized reason', (tester) async {
    await _pump(tester, _task(error: forbidden));

    expect(find.text('Error'), findsOneWidget);
    expect(find.text('Access denied'), findsOneWidget);
    expect(find.text(forbidden.detail), findsNothing);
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
      'http_403': '访问被拒绝',
      'http_404': '资源不存在',
      'http_500': '服务器异常',
      'http_418': 'HTTP 418',
      'disk_full': '磁盘空间不足',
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
      expect(find.text('Access denied'), findsNothing);
    });
  }
}
