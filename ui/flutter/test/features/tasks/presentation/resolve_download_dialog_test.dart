import 'dart:async';

import 'package:flutter/widgets.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/api/model/create_task_batch.dart';
import 'package:gopeed/api/model/options.dart';
import 'package:gopeed/api/model/request.dart';
import 'package:gopeed/api/model/resource.dart';
import 'package:gopeed/api/model/resolve_result.dart';
import 'package:gopeed/core/capabilities/app_capabilities.dart';
import 'package:gopeed/core/capabilities/capability_rpc.dart';
import 'package:gopeed/core/capabilities/gopeed_capability.dart';
import 'package:gopeed/features/tasks/application/download_progress_submission.dart';
import 'package:gopeed/features/tasks/application/pending_download.dart';
import 'package:gopeed/features/tasks/presentation/widgets/resolve_download_dialog.dart';
import 'package:gopeed/features/tasks/presentation/widgets/resolve_file_tree.dart';
import 'package:gopeed/shared/theme/app_theme.dart';
import 'package:gopeed/shared/widgets/app_loading_button.dart';
import 'package:gopeed/shared/widgets/app_tooltip.dart';
import 'package:gopeed/shared/widgets/file_tree_horizontal_viewport.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

PendingDownload pending(String id) => PendingDownload(
  id: id,
  request: Request(url: 'https://example.com/$id'),
  options: Options(),
);
ResolveResult resolved(String name) => ResolveResult(
  id: name,
  res: Resource(files: [FileInfo(name: name)]),
);

Future<void> open(
  WidgetTester tester,
  List<PendingDownload> sources,
  CapabilityRegistry registry, {
  ValueChanged<bool>? onClose,
  FutureOr<void> Function(List<DownloadSubmission>)? onSubmissionCompleted,
  double width = 900,
}) async {
  tester.view.physicalSize = Size(width, 800);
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
            final result = await showResolveDownloadsDialog(
              context,
              sources: sources,
              service: GopeedService(LocalCapabilityInvoker(registry)),
              onSubmissionCompleted: onSubmissionCompleted,
            );
            onClose?.call(result);
          },
          child: const Text('Open'),
        ),
      ),
    ),
  );
  await tester.tap(find.text('Open'));
  await tester.pump();
  await tester.pump(const Duration(milliseconds: 300));
}

void main() {
  for (final initialName in ['', 'meeting-notes']) {
    testWidgets('single file rename selects the stem (initial name: "$initialName")', (tester) async {
      final source = PendingDownload(
        id: 'report',
        request: Request(url: 'https://example.com/download'),
        options: Options(name: initialName),
      );
      CreateTaskBatch? submitted;
      final registry = CapabilityRegistry(createAppCapabilityCodecs())
        ..bind(GopeedMethods.resolve, (_) => resolved('report.pdf'))
        ..bind(GopeedMethods.createTaskBatch, (batch) {
          submitted = batch;
          return CreateTaskBatchResult(taskIds: ['task']);
        });
      await open(tester, [source], registry);

      final rename = find.byKey(const ValueKey('resolve-rename-input'));
      expect(rename, findsOneWidget);
      await tester.tap(rename);
      await tester.pump();
      final editable = tester.widget<EditableText>(find.descendant(of: rename, matching: find.byType(EditableText)));
      final expectedStem = initialName.isEmpty ? 'report' : initialName;
      expect(editable.controller.text, '$expectedStem.pdf');
      expect(editable.controller.selection, TextSelection(baseOffset: 0, extentOffset: expectedStem.length));

      if (initialName.isEmpty) {
        final suffix = editable.controller.selection.textAfter(editable.controller.text);
        tester.testTextInput.updateEditingValue(
          TextEditingValue(text: 'meeting-notes$suffix', selection: const TextSelection.collapsed(offset: 13)),
        );
      } else {
        await tester.enterText(rename, 'meeting-notes.txt');
      }
      await tester.pump();
      await tester.tap(find.byKey(const ValueKey('resolve-create-button')));
      await tester.pumpAndSettle();
      expect(submitted?.reqs?.single.opts?.name, initialName.isEmpty ? 'meeting-notes.pdf' : 'meeting-notes.txt');
    });
  }

  testWidgets('rename after a failed create is resubmitted on retry', (tester) async {
    final source = PendingDownload(
      id: 'report',
      request: Request(url: 'https://example.com/download'),
      options: Options(),
    );
    final batches = <CreateTaskBatch>[];
    var fail = true;
    final registry = CapabilityRegistry(createAppCapabilityCodecs())
      ..bind(GopeedMethods.resolve, (_) => resolved('first.pdf'))
      ..bind(GopeedMethods.createTaskBatch, (batch) {
        batches.add(batch);
        if (fail) throw StateError('temporary failure');
        return CreateTaskBatchResult(taskIds: ['task']);
      });
    await open(tester, [source], registry);

    await tester.tap(find.byKey(const ValueKey('resolve-create-button')));
    await tester.pumpAndSettle();
    expect(source.created, isFalse);
    expect(batches.single.reqs!.single.opts!.name, isEmpty);

    fail = false;
    await tester.enterText(find.byKey(const ValueKey('resolve-rename-input')), 'second.pdf');
    await tester.pump();
    await tester.tap(find.byKey(const ValueKey('resolve-create-button')));
    await tester.pumpAndSettle();
    expect(source.created, isTrue);
    expect(batches, hasLength(2));
    expect(batches.last.reqs!.single.opts!.name, 'second.pdf');
    expect(tester.takeException(), isNull);
  });

  testWidgets('cancel releases a ready preview resource', (tester) async {
    final released = <String>[];
    final registry = CapabilityRegistry(createAppCapabilityCodecs())
      ..bind(GopeedMethods.resolve, (_) => resolved('ready-rid'))
      ..bind(const RpcMethod<String, RpcUnit>('gopeed.releaseResolve'), (id) {
        released.add(id);
        return const RpcUnit();
      });
    await open(tester, [pending('torrent')], registry);
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('resolve-cancel-button')));
    await tester.pumpAndSettle();
    expect(released, contains('ready-rid'));
  });

  testWidgets('cancel releases a late preview result', (tester) async {
    final response = Completer<ResolveResult>();
    final released = <String>[];
    final registry = CapabilityRegistry(createAppCapabilityCodecs())
      ..bind(GopeedMethods.resolve, (_) => response.future)
      ..bind(const RpcMethod<String, RpcUnit>('gopeed.releaseResolve'), (id) {
        released.add(id);
        return const RpcUnit();
      });
    await open(tester, [pending('torrent')], registry);
    await tester.tap(find.byKey(const ValueKey('resolve-close-button')));
    await tester.pumpAndSettle();
    response.complete(resolved('late-rid'));
    await tester.pumpAndSettle();
    expect(released, contains('late-rid'));
  });

  testWidgets('cancel sends the request ID before a preview completes', (tester) async {
    final response = Completer<ResolveResult>();
    final released = <String>[];
    String? requestedID;
    final registry = CapabilityRegistry(createAppCapabilityCodecs())
      ..bind(GopeedMethods.resolve, (request) {
        requestedID = request.id;
        return response.future;
      })
      ..bind(GopeedMethods.releaseResolve, (id) {
        released.add(id);
        return const RpcUnit();
      });
    await open(tester, [pending('torrent')], registry);
    await tester.tap(find.byKey(const ValueKey('resolve-close-button')));
    await tester.pumpAndSettle();
    expect(requestedID, isNotEmpty);
    expect(released, contains(requestedID));
    response.complete(
      ResolveResult(
        id: requestedID!,
        res: Resource(files: [FileInfo(name: 'late.txt')]),
      ),
    );
    await tester.pumpAndSettle();
    expect(released.where((id) => id == requestedID), hasLength(2));
  });

  testWidgets('successful creation keeps task-owned resources', (tester) async {
    final released = <String>[];
    final registry = CapabilityRegistry(createAppCapabilityCodecs())
      ..bind(GopeedMethods.resolve, (_) => resolved('task-owned'))
      ..bind(GopeedMethods.createTaskBatch, (_) => CreateTaskBatchResult(taskIds: ['task']))
      ..bind(GopeedMethods.releaseResolve, (id) {
        released.add(id);
        return const RpcUnit();
      });
    await open(tester, [pending('torrent')], registry);
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('resolve-create-button')));
    await tester.pumpAndSettle();
    expect(released, isEmpty);
  });
  for (final width in [390.0, 700.0, 1024.0, 1920.0]) {
    testWidgets('file list fits and exposes ready selections at width $width', (tester) async {
      final registry = CapabilityRegistry(createAppCapabilityCodecs())
        ..bind(GopeedMethods.resolve, (_) => resolved('file.txt'));
      await open(tester, [pending('source')], registry, width: width);
      await tester.pumpAndSettle();
      expect(find.text('File List'), findsOneWidget);
      final dialog = tester.widget<shad.AlertDialog>(find.byType(shad.AlertDialog));
      final title = tester.getRect(find.byWidget(dialog.title!));
      final tree = tester.getRect(find.byType(ResolveFileTree));
      expect(tree.left, closeTo(title.left, 1));
      expect(tree.right, closeTo(title.right, 1));
      expect(tester.widget<AppLoadingButton>(find.byKey(const ValueKey('resolve-create-button'))).onPressed, isNotNull);
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets('long pending links scroll with the tree before and after resolving on narrow screens', (tester) async {
    final response = Completer<ResolveResult>();
    final url = 'https://pan.quark.cn/s/${List.filled(8, 'long-resource-link').join('-')}';
    final source = PendingDownload(
      id: 'long',
      request: Request(url: url),
      options: Options(),
    );
    final registry = CapabilityRegistry(createAppCapabilityCodecs())
      ..bind(GopeedMethods.resolve, (_) => response.future);
    await open(tester, [source], registry, width: 320);
    expect(find.byType(FileTreeHorizontalViewport), findsOneWidget);
    final paragraph = tester.renderObject<RenderParagraph>(find.text(url));
    expect(paragraph.didExceedMaxLines, isTrue);
    expect(paragraph.overflow, TextOverflow.ellipsis);
    expect(paragraph.text.toPlainText(), url);
    expect(find.byWidgetPredicate((widget) => widget is AppTooltip && widget.message == url), findsOneWidget);
    final label = find.byKey(const ValueKey('resolve-tree-name-scroll-folder:long'));
    final before = tester.getTopLeft(find.text(url));
    final expand = find.byKey(const ValueKey('resolve-tree-node-expand-folder:long'));
    final expandBefore = tester.getTopLeft(expand);
    await tester.dragFrom(tester.getTopLeft(label) + const Offset(20, 8), const Offset(-100, 0));
    // The pending indicator animates continuously, so do not wait for settling.
    await tester.pump(const Duration(seconds: 1));
    final delta = tester.getTopLeft(find.text(url)).dx - before.dx;
    expect(delta, lessThan(0));
    expect(tester.getTopLeft(expand).dx - expandBefore.dx, closeTo(delta, 0.01));
    final horizontal = tester.widget<SingleChildScrollView>(
      find.byKey(const ValueKey('resolve-tree-horizontal-scroll')),
    );
    horizontal.controller!.jumpTo(horizontal.controller!.position.maxScrollExtent);
    await tester.pump();
    expect(
      paragraph.getBoxesForSelection(TextSelection(baseOffset: url.length - 4, extentOffset: url.length)),
      isNotEmpty,
    );
    response.complete(resolved('resolved-file.txt'));
    await tester.pumpAndSettle();
    expect(find.descendant(of: find.byType(ResolveFileTree), matching: find.text('resolved-file.txt')), findsOneWidget);
    expect(find.byType(FileTreeHorizontalViewport), findsOneWidget);
    expect(source.selected, {0});
    expect(tester.takeException(), isNull);
  });

  testWidgets('shows all roots immediately and resolves sequentially while preserving choices', (tester) async {
    final calls = <String>[];
    final responses = [Completer<ResolveResult>(), Completer<ResolveResult>()];
    final registry = CapabilityRegistry(createAppCapabilityCodecs())
      ..bind(GopeedMethods.resolve, (request) {
        calls.add(request.req!.url);
        return responses[calls.length - 1].future;
      });
    final sources = [pending('a'), pending('b')];
    await open(tester, sources, registry);
    expect(find.text('File List'), findsOneWidget);
    expect(find.text('https://example.com/a'), findsOneWidget);
    expect(find.text('https://example.com/b'), findsOneWidget);
    expect(calls, ['https://example.com/a']);
    expect(tester.widget<AppLoadingButton>(find.byKey(const ValueKey('resolve-create-button'))).onPressed, isNull);
    expect(find.byWidgetPredicate((w) => w is AppTooltip && w.message == 'Waiting to resolve'), findsOneWidget);
    responses.first.complete(resolved('first.txt'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 300));
    expect(calls, ['https://example.com/a', 'https://example.com/b']);
    expect(find.text('first.txt'), findsOneWidget);
    await tester.tap(find.byKey(const ValueKey('resolve-tree-name-scroll-file:a:0')));
    await tester.pump();
    expect(sources.first.selected, isEmpty);
    responses.last.complete(resolved('second.txt'));
    await tester.pumpAndSettle();
    expect(sources.first.selected, isEmpty);
    expect(sources.last.selected, {0});
    expect(tester.widget<AppLoadingButton>(find.byKey(const ValueKey('resolve-create-button'))).onPressed, isNotNull);
    expect(tester.takeException(), isNull);
  });

  for (final filters in [
    <String>['video'],
    <String>['video', 'audio'],
  ]) {
    testWidgets('new files clear type highlights without changing previous selections ($filters)', (tester) async {
      final response = Completer<ResolveResult>();
      final first = pending('first')
        ..result = ResolveResult(
          res: Resource(
            name: 'bundle',
            files: [
              FileInfo(name: 'video.mp4', size: 10),
              FileInfo(name: 'song.mp3', size: 20),
              FileInfo(name: 'picture.png', size: 30),
            ],
          ),
        )
        ..selected.addAll([0, 1, 2]);
      final second = pending('second');
      final batches = <CreateTaskBatch>[];
      final registry = CapabilityRegistry(createAppCapabilityCodecs())
        ..bind(GopeedMethods.resolve, (_) => response.future)
        ..bind(GopeedMethods.createTaskBatch, (batch) {
          batches.add(batch);
          return CreateTaskBatchResult(taskIds: ['created']);
        });
      await open(tester, [first, second], registry);
      for (final filter in filters) {
        await tester.tap(find.byKey(ValueKey('resolve-tree-filter-$filter')));
        await tester.pump();
        // Each selection is written back by the parent and rebuilds the tree.
        expect(typeFilterActive(tester, filter), isTrue);
      }
      final expectedFirst = filters.length == 1 ? {0} : {0, 1};
      expect(first.selected, expectedFirst);
      expect(tester.widget<AppLoadingButton>(find.byKey(const ValueKey('resolve-create-button'))).onPressed, isNull);
      final incoming = filters.length == 1 ? 'new-audio.mp3' : 'new-image.png';
      response.complete(
        ResolveResult(
          id: 'incoming-rid',
          res: Resource(files: [FileInfo(name: incoming, size: 40)]),
        ),
      );
      await tester.pumpAndSettle();
      expect(first.selected, expectedFirst);
      expect(second.selected, {0});
      for (final filter in filters) {
        expect(typeFilterActive(tester, filter), isFalse);
      }
      expect(find.text('${expectedFirst.length + 1} / 4 selected'), findsOneWidget);
      final size = tester.widget<Text>(find.byKey(const ValueKey('resolve-tree-selected-size'))).data;
      expect(size, '${filters.length == 1 ? 50 : 70} B');
      await tester.tap(find.byKey(const ValueKey('resolve-create-button')));
      await tester.pumpAndSettle();
      expect(batches, hasLength(2));
      expect(batches.first.group, isTrue);
      expect(
        batches.first.reqs!.map((item) => item.opts!.name),
        filters.length == 1 ? ['video.mp4'] : ['video.mp4', 'song.mp3'],
      );
      expect(batches.last.group, isFalse);
      expect(batches.last.reqs!.single.rid, 'incoming-rid');
      expect(batches.last.reqs!.single.opts!.selectFiles, [0]);
      expect(tester.takeException(), isNull);
    });
  }

  testWidgets('a failed source preserves type highlights and the successful source selection', (tester) async {
    final response = Completer<ResolveResult>();
    final first = pending('first')
      ..result = ResolveResult(
        res: Resource(
          files: [
            FileInfo(name: 'video.mp4'),
            FileInfo(name: 'song.mp3'),
          ],
        ),
      )
      ..selected.addAll([0, 1]);
    final second = pending('failed');
    final registry = CapabilityRegistry(createAppCapabilityCodecs())
      ..bind(GopeedMethods.resolve, (_) => response.future);
    await open(tester, [first, second], registry);
    await tester.tap(find.byKey(const ValueKey('resolve-tree-filter-video')));
    await tester.pump();
    expect(typeFilterActive(tester, 'video'), isTrue);
    response.completeError(StateError('unavailable'));
    await tester.pumpAndSettle();
    expect(first.selected, {0});
    expect(second.selected, isEmpty);
    expect(typeFilterActive(tester, 'video'), isTrue);
    expect(find.text('1 / 2 selected'), findsOneWidget);
    expect(tester.widget<AppLoadingButton>(find.byKey(const ValueKey('resolve-create-button'))).onPressed, isNotNull);
    await tester.tap(find.byKey(const ValueKey('resolve-cancel-button')));
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
  });

  testWidgets('same-name sources synchronize individual, root and all-file selections', (tester) async {
    final sources = [
      for (final id in ['first', 'second'])
        pending(id)
          ..result = ResolveResult(
            res: Resource(
              name: 'bundle',
              files: [
                FileInfo(name: 'a.txt'),
                FileInfo(name: 'b.txt'),
              ],
            ),
          )
          ..selected.addAll([0, 1]),
    ];
    await open(tester, sources, CapabilityRegistry(createAppCapabilityCodecs()));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('resolve-tree-name-scroll-file:first:0')));
    await tester.pumpAndSettle();
    expect(sources.first.selected, {1});
    expect(sources.last.selected, {0, 1});

    await tester.tap(find.byKey(const ValueKey('resolve-tree-name-scroll-folder:second')));
    await tester.pumpAndSettle();
    expect(sources.first.selected, {1});
    expect(sources.last.selected, isEmpty);
    await tester.tap(find.byKey(const ValueKey('resolve-tree-name-scroll-file:first:1')));
    await tester.pumpAndSettle();
    expect(sources.first.selected, isEmpty);
    expect(tester.widget<AppLoadingButton>(find.byKey(const ValueKey('resolve-create-button'))).onPressed, isNull);

    final selectAll = find.descendant(of: find.byType(ResolveFileTree), matching: find.byType(shad.Checkbox)).first;
    await tester.tap(selectAll);
    await tester.pumpAndSettle();
    expect(sources.every((source) => source.selected.length == 2 && source.selected.containsAll([0, 1])), isTrue);
    await tester.tap(selectAll);
    await tester.pumpAndSettle();
    expect(sources.every((source) => source.selected.isEmpty), isTrue);
    await tester.tap(find.byKey(const ValueKey('resolve-cancel-button')));
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
  });

  testWidgets('cancel stops the queue and ignores the late response', (tester) async {
    final response = Completer<ResolveResult>();
    var calls = 0;
    final registry = CapabilityRegistry(createAppCapabilityCodecs())
      ..bind(GopeedMethods.resolve, (_) {
        calls++;
        return response.future;
      });
    bool? closed;
    await open(tester, [pending('a'), pending('b')], registry, onClose: (value) => closed = value);
    await tester.tap(find.byKey(const ValueKey('resolve-close-button')));
    await tester.pumpAndSettle();
    response.complete(resolved('late.txt'));
    await tester.pumpAndSettle();
    expect(calls, 1);
    expect(closed, isFalse);
    expect(find.text('late.txt'), findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('failed root is disabled and only ready selections enter a single batch', (tester) async {
    final batches = <CreateTaskBatch>[];
    final registry = CapabilityRegistry(createAppCapabilityCodecs())
      ..bind(GopeedMethods.resolve, (request) {
        if (request.req!.url.endsWith('/bad')) throw StateError('unavailable');
        return resolved('ready.txt');
      })
      ..bind(GopeedMethods.createTaskBatch, (batch) {
        batches.add(batch);
        return CreateTaskBatchResult(taskIds: ['created']);
      });
    bool? closed;
    await open(tester, [pending('bad'), pending('good')], registry, onClose: (value) => closed = value);
    await tester.pumpAndSettle();
    expect(find.textContaining('unavailable'), findsNothing);
    expect(find.byWidgetPredicate((w) => w is AppTooltip && w.message.contains('unavailable')), findsOneWidget);
    await tester.tap(find.byKey(const ValueKey('resolve-create-button')));
    await tester.pumpAndSettle();
    expect(batches.single.reqs!.single.rid, 'ready.txt');
    expect(closed, isTrue);
    expect(tester.takeException(), isNull);
  });
  testWidgets('partial failure retry keeps the full submission plan for progress decisions', (tester) async {
    final groupSource = pending('group')
      ..result = ResolveResult(
        res: Resource(
          name: 'bundle',
          files: [FileInfo(name: 'a.txt'), FileInfo(name: 'b.txt')],
        ),
      )
      ..selected.addAll([0, 1]);
    final singleSource = pending('single')
      ..result = ResolveResult(
        id: 'single-rid',
        res: Resource(files: [FileInfo(name: 'single.txt')]),
      )
      ..selected.add(0);
    var failSingle = true;
    final submittedGroups = <bool>[];
    final registry = CapabilityRegistry(createAppCapabilityCodecs())
      ..bind(GopeedMethods.createTaskBatch, (batch) {
        submittedGroups.add(batch.group);
        if (!batch.group && failSingle) throw StateError('partial failure');
        return CreateTaskBatchResult(
          taskIds: batch.group ? ['member-a', 'member-b'] : ['single-task'],
          parentId: batch.group ? 'group-parent' : null,
        );
      });
    List<DownloadSubmission>? completed;
    await open(
      tester,
      [groupSource, singleSource],
      registry,
      onSubmissionCompleted: (plan) => completed = plan,
    );
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('resolve-create-button')));
    await tester.pumpAndSettle();
    expect(completed, isNull);
    expect(groupSource.created, isTrue);
    expect(singleSource.created, isFalse);

    failSingle = false;
    await tester.tap(find.byKey(const ValueKey('resolve-create-button')));
    await tester.pumpAndSettle();
    expect(submittedGroups, [true, false, false]);
    expect(completed, hasLength(2));
    expect(completed!.every((batch) => batch.result != null), isTrue);
    expect(
      downloadProgressTargetForSubmission([for (final batch in completed!) batch.progressSubmission]),
      isNull,
    );
    expect(tester.takeException(), isNull);
  });
}

bool typeFilterActive(WidgetTester tester, String filter) {
  final decoration =
      tester
              .widget<DecoratedBox>(
                find
                    .descendant(
                      of: find.byKey(ValueKey('resolve-tree-filter-$filter')),
                      matching: find.byType(DecoratedBox),
                    )
                    .first,
              )
              .decoration
          as BoxDecoration;
  return decoration.color != null;


}
