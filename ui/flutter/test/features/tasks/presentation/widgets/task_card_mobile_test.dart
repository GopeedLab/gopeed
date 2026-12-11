import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/api/model/task.dart' as api_task;
import 'package:gopeed/features/tasks/domain/task_record.dart';
import 'package:gopeed/features/tasks/presentation/widgets/task_card/task_card_mobile.dart';
import 'package:gopeed/shared/theme/app_component_themes.dart';
import 'package:gopeed/shared/theme/app_theme.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

void main() {
  testWidgets('a finished task on mobile opens the file instead of revealing it', (tester) async {
    final calls = <String>[];
    await _pump(tester, TargetPlatform.android, calls);

    expect(find.byKey(const ValueKey('task-card-action-reveal')), findsNothing);
    await tester.tap(find.byKey(const ValueKey('task-card-action-open')));
    // The card's double tap recognizer holds the single tap until it expires.
    await tester.pump(const Duration(milliseconds: 400));
    expect(calls, ['open']);
    // The binding checks this before tear downs run, so clear it in the body.
    debugDefaultTargetPlatformOverride = null;
  });

  testWidgets('a finished task on desktop reveals the file in its folder', (tester) async {
    final calls = <String>[];
    await _pump(tester, TargetPlatform.windows, calls);

    expect(find.byKey(const ValueKey('task-card-action-open')), findsNothing);
    await tester.tap(find.byKey(const ValueKey('task-card-action-reveal')));
    await tester.pump(const Duration(milliseconds: 400));
    expect(calls, ['reveal']);
    debugDefaultTargetPlatformOverride = null;
  });

  testWidgets('stateful cards keep only the actions their status offers', (tester) async {
    final calls = <String>[];
    await _pump(tester, TargetPlatform.android, calls, completed: false);

    expect(find.byKey(const ValueKey('task-card-action-open')), findsNothing);
    await tester.tap(find.byKey(const ValueKey('task-card-action-pause')));
    await tester.pump();
    expect(calls, ['pause']);
    debugDefaultTargetPlatformOverride = null;
  });
}

Future<void> _pump(
  WidgetTester tester,
  TargetPlatform platform,
  List<String> calls, {
  bool completed = true,
}) async {
  debugDefaultTargetPlatformOverride = platform;
  await tester.pumpWidget(
    shad.ShadcnApp(
      theme: AppTheme.light(),
      materialTheme: AppTheme.materialLight(),
      home: shad.Scaffold(
        child: AppComponentThemes(
          child: Center(
            child: SizedBox(
              width: 600,
              child: TaskCardMobile(
                task: TaskRecord(
                  id: 'done',
                  name: 'gopeed.apk',
                  status: completed ? TaskStatus.completed : TaskStatus.downloading,
                  downloaded: '12 MB',
                  url: 'https://example.com/gopeed.apk',
                  storagePath: '/downloads/gopeed.apk',
                  files: const [],
                  uploading: false,
                  protocol: api_task.Protocol.http,
                  progress: completed ? 1 : 0.4,
                ),
                selected: false,
                batchMode: false,
                selectedInBatch: false,
                onPressed: () {},
                onToggleBatch: () {},
                onPause: () => calls.add('pause'),
                onOpen: () => calls.add('open'),
                onReveal: () => calls.add('reveal'),
                onDelete: () => calls.add('delete'),
              ),
            ),
          ),
        ),
      ),
    ),
  );
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 200));
}
