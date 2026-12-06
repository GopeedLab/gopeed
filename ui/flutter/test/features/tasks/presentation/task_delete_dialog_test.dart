import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/features/tasks/presentation/widgets/task_delete_dialog.dart';
import 'package:gopeed/shared/theme/app_theme.dart';
import 'package:gopeed/shared/theme/app_palette.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

void main() {
  for (final (width, dark) in [(390.0, false), (700.0, false), (1024.0, false), (1024.0, true)]) {
    testWidgets('group deletion confirms affected downloads and files at width $width (dark: $dark)', (tester) async {
      tester.view.physicalSize = Size(width, 800);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      bool? keepFiles;
      await tester.pumpWidget(
        shad.ShadcnApp(
          theme: dark ? AppTheme.dark() : AppTheme.light(),
          materialTheme: dark ? AppTheme.materialDark() : AppTheme.materialLight(),
          home: Builder(
            builder: (context) => shad.PrimaryButton(
              onPressed: () async {
                keepFiles = await showTaskDeleteDialog(
                  context,
                  taskCount: 1,
                  keepFiles: true,
                  memberCount: 65,
                  fileCount: 65,
                );
              },
              child: const Text('Open delete dialog'),
            ),
          ),
        ),
      );
      await tester.tap(find.text('Open delete dialog'));
      await tester.pumpAndSettle();
      expect(find.text('Affects 65 downloads and 65 files.'), findsOneWidget);
      final dialogContext = tester.element(find.byType(shad.AlertDialog));
      final route = ModalRoute.of(dialogContext)!;
      expect(route.barrierColor, (dark ? AppPalette.dark : AppPalette.light).dialogBackdrop);
      expect(route.filter, isNotNull);
      expect(find.ancestor(of: find.byType(shad.AlertDialog), matching: find.byType(BackdropFilter)), findsNothing);
      final barriers = tester
          .widgetList<CustomPaint>(find.byType(CustomPaint))
          .map((widget) => widget.painter)
          .whereType<shad.SurfaceBarrierPainter>();
      expect(barriers, isNotEmpty);
      expect(barriers.every((painter) => painter.barrierColor.a == 0), isTrue);
      await tester.tapAt(const Offset(5, 5));
      await tester.pumpAndSettle();
      expect(find.byType(shad.AlertDialog), findsOneWidget);
      final deleteFilesSwitch = find.byKey(const ValueKey('task-delete-files-switch'));
      expect(tester.widget<shad.Switch>(deleteFilesSwitch).value, isFalse);
      expect(keepFiles, isNull);
      await tester.tap(find.text('Delete'));
      await tester.pumpAndSettle();
      expect(keepFiles, isTrue);
      expect(tester.takeException(), isNull);
    });
  }
}
