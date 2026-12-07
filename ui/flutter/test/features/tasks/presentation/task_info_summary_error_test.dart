import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/features/tasks/application/task_failure_controller.dart';
import 'package:gopeed/features/tasks/domain/task_record.dart';
import 'package:gopeed/features/tasks/presentation/widgets/task_info_summary.dart';
import 'package:gopeed/shared/theme/app_theme.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

TaskRecord _task({TaskStatus status = TaskStatus.failed}) => TaskRecord(
  id: 'task-1',
  name: 'ubuntu.iso',
  status: status,
  downloaded: '0 B',
  url: 'https://example.com/ubuntu.iso',
  storagePath: '/tmp/ubuntu.iso',
  files: const [],
  uploading: false,
);

class _FixedFailures extends TaskFailureNotifier {
  _FixedFailures(this.reasons);

  final Map<String, String> reasons;

  @override
  Map<String, String> build() => reasons;
}

Future<void> _pump(WidgetTester tester, TaskRecord task, {Map<String, String> reasons = const {}}) async {
  tester.view.physicalSize = const Size(390, 800);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
  await tester.pumpWidget(
    ProviderScope(
      overrides: [taskFailureProvider.overrideWith(() => _FixedFailures(reasons))],
      child: shad.ShadcnApp(
        theme: AppTheme.dark(),
        materialTheme: AppTheme.materialDark(),
        home: shad.Scaffold(child: TaskInfoSummary(task: task)),
      ),
    ),
  );
  await tester.pump();
}

void main() {
  testWidgets('a failed task shows the reason reported by the task.error event', (tester) async {
    await _pump(tester, _task(), reasons: const {'task-1': 'http request fail, code: 404'});

    expect(find.text('Error'), findsOneWidget);
    expect(find.text('http request fail, code: 404'), findsOneWidget);
  });

  testWidgets('a failed task without a recorded reason shows no empty row', (tester) async {
    await _pump(tester, _task());

    expect(find.text('Error'), findsNothing);
  });

  testWidgets('a reason recorded for another task is not used', (tester) async {
    await _pump(tester, _task(), reasons: const {'task-9': 'timeout'});

    expect(find.text('timeout'), findsNothing);
  });
}
