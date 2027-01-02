import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/api/model/create_task_batch.dart';
import 'package:gopeed/api/model/resolve_result.dart';
import 'package:gopeed/core/capabilities/app_capabilities.dart';
import 'package:gopeed/core/capabilities/capability_rpc.dart';
import 'package:gopeed/core/capabilities/gopeed_capability.dart';
import 'package:gopeed/features/tasks/presentation/widgets/resolve_file_tree.dart';
import 'package:gopeed/shared/widgets/app_loading_button.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

import 'resolve_download_dialog_test.dart' show open, pending;

void main() {
  test('a malformed page can be retried without appending partial rows', () async {
    final source = pending('docs');
    var attempts = 0;
    final registry = CapabilityRegistry(createAppCapabilityCodecs())
      ..bind(
        GopeedMethods.resolve,
        (_) => ResolveResult.fromJson({
          'previewId': 'session',
          'res': {
            'lazyFiles': {'items': [], 'nextCursor': 'more'},
          },
        }),
      )
      ..bind(GopeedMethods.loadFiles, (input) {
        expect(input['cursor'], 'more');
        return {
          'items': [
            {
              'index': 42,
              'name': 'a',
              'req': {'url': 'https://example.org/a'},
            },
            if (attempts++ == 0) {'index': 43, 'name': 'missing request'},
          ],
        };
      });
    await source.resolve(GopeedService(LocalCapabilityInvoker(registry)));
    final tree = source.tree!;
    await tree.onLoadFiles(tree.root);
    expect(tree.root.error, isNotNull);
    expect(source.files, isEmpty);
    expect(tree.root.children, isEmpty);
    await tree.onLoadFiles(tree.root);
    expect(tree.root.error, isNull);
    expect(tree.previewIndexes, [42]);
    expect(source.files.single.name, 'a');
  });

  test('lazy batch options before expansion and file overrides use host indexes', () async {
    final source = pending('repo');
    Map<String, dynamic> field(bool value) => {'name': 'images', 'type': 'boolean', 'title': 'Images', 'value': value};
    Map<String, dynamic> item(int index, bool images) => {
      'index': index,
      'name': images ? 'full.pdf' : 'plain.pdf',
      'size': images ? 100 : 50,
      'options': [field(images)],
      'path': 'docs',
      'req': {'url': 'https://example.org/$index'},
    };
    var calls = 0;
    final registry = CapabilityRegistry(createAppCapabilityCodecs())
      ..bind(
        GopeedMethods.resolve,
        (_) => ResolveResult.fromJson({
          'previewId': 'test',
          'res': {
            'options': [field(true)],
            'lazyFiles': {
              'items': [
                {'folderId': 'docs', 'name': 'docs'},
              ],
            },
          },
        }),
      )
      ..bind(GopeedMethods.updateResolveOptions, (input) {
        expect(input['batch'], {'images': false});
        if (calls++ == 0) {
          expect(input['files'], isEmpty);
          return {'files': <dynamic>[]};
        }
        expect(input['files'], [
          {
            'index': 42,
            'overrides': {'images': true},
          },
        ]);
        return {
          'files': [item(42, true)],
        };
      })
      ..bind(
        GopeedMethods.loadFiles,
        (_) => {
          'items': [item(42, false)],
          'nextCursor': 'more',
        },
      )
      ..bind(GopeedMethods.loadSelection, (input) {
        expect(input['selection']['folders'], [
          {'folderId': 'docs', 'selected': true},
        ]);
        return {
          'files': [item(17, false), item(42, true)],
        };
      });
    final service = GopeedService(LocalCapabilityInvoker(registry));
    await source.resolve(service);
    final tree = source.tree!;
    final dir = tree.root.children.single;
    dir.check(true);
    source.downloadOptions.batch['images'] = false;
    await source.refreshOptions(service);
    expect(source.previewError, isNull);
    expect(calls, 1);
    await tree.onLoadFiles(dir);
    expect(source.fileName(0), 'plain.pdf');
    source.downloadOptions.overrides[0] = {'images': true};
    await source.refreshOptions(service);
    expect(source.previewError, isNull);
    expect(calls, 2);
    expect(source.fileName(0), 'full.pdf');
    source.collected = await tree.collect((_) => true);
    final tasks = source.creationItems();
    expect(tasks.map((i) => i.req!.extension!.options!['images']), [false, true]);
    expect(tasks.map((i) => i.opts!.name), ['plain.pdf', 'full.pdf']);
    expect(tasks.map((i) => i.opts!.path), ['docs', 'docs']);
    expect(source.files.length, 1);
  });

  for (final level in [1, 2, 3]) {
    testWidgets('lazy initialLevel $level expands first pages only', (tester) async {
      final reads = <String>[];
      final source = pending('repo');
      final registry = CapabilityRegistry(createAppCapabilityCodecs())
        ..bind(
          GopeedMethods.resolve,
          (_) => ResolveResult.fromJson({
            'previewId': 'preview',
            'res': {
              'name': 'repo',
              'initialLevel': level,
              'lazyFiles': {
                'items': [
                  {'folderId': 'a', 'name': 'Folder A'},
                  {'folderId': 'b', 'name': 'Folder B'},
                ],
                'nextCursor': 'rootMore',
              },
            },
          }),
        )
        ..bind(GopeedMethods.loadFiles, (request) {
          expect(request['cursor'], isNull);
          final folder = request['folderId'] as String;
          reads.add(folder);
          return {
            'items': [
              if (folder == 'a') {'folderId': 'c', 'name': 'Folder C'},
              {
                'index': reads.length - 1,
                'name': '$folder.txt',
                'req': {'url': 'https://example.org/$folder'},
              },
            ],
            'nextCursor': '${folder}More',
          };
        })
        ..bind(GopeedMethods.releasePreview, (_) => const RpcUnit());
      await open(tester, [source], registry);
      await tester.pumpAndSettle();
      expect(reads, [
        if (level >= 2) ...['a', 'b'],
        if (level == 3) 'c',
      ]);
      expect(find.text('a.txt'), level >= 2 ? findsOneWidget : findsNothing);
      expect(find.text('c.txt'), level == 3 ? findsOneWidget : findsNothing);
      expect(source.hasSelection, isFalse);
    });
  }

  testWidgets('lazy selection uses standard columns, inherited bytes, exceptions and file filters', (tester) async {
    Map<String, dynamic> file(int index, String name, int bytes) => {
      'index': index,
      'name': name,
      'size': bytes,
      'req': {'url': 'https://example.org/$name'},
    };
    var reads = 0;
    final source = pending('repo');
    final registry = CapabilityRegistry(createAppCapabilityCodecs())
      ..bind(
        GopeedMethods.resolve,
        (_) => ResolveResult.fromJson({
          'previewId': 'session',
          'res': {
            'name': 'gopeed',
            'lazyFiles': {
              'items': [
                {'folderId': 'album', 'name': 'Photos'},
                file(0, 'music.mp3', 50),
              ],
            },
          },
        }),
      )
      ..bind(GopeedMethods.loadFiles, (request) {
        reads++;
        if (request['folderId'] == 'album') {
          return {
            'items': [
              {'folderId': 'clips', 'name': 'Clips'},
              file(1, 'a.PNG', 10),
            ],
          };
        }
        return request['cursor'] == null
            ? {
                'items': [file(2, 'b.mp4', 30)],
                'nextCursor': 'next',
              }
            : {
                'items': [file(3, 'c.jpg', 40)],
              };
      })
      ..bind(GopeedMethods.releasePreview, (_) => const RpcUnit());
    await open(tester, [source], registry);
    await tester.pumpAndSettle();
    Finder byKey(String key) => find.byKey(ValueKey(key));
    Future<void> press(Finder target) async {
      await tester.tap(target);
      await tester.pumpAndSettle();
    }

    void stats(String expected, String bytes) {
      expect(tester.widget<Text>(byKey('resolve-tree-selected-count')).data, expected);
      expect(tester.widget<Text>(byKey('resolve-tree-selected-size')).data, bytes);
    }

    expect(find.byType(ResolveFileTree), findsOneWidget);
    expect(find.text('gopeed'), findsNothing);
    expect(find.text('Name'), findsOneWidget);
    expect(byKey('resolve-tree-filters'), findsOneWidget);
    expect(byKey('resolve-tree-footer'), findsOneWidget);
    void noStats() {
      expect(byKey('resolve-tree-selection-stats'), findsNothing);
      expect(byKey('resolve-tree-selected-size'), findsNothing);
      expect(byKey('resolve-tree-filters'), findsOneWidget);
    }

    noStats();
    await press(byKey('lazy-check-album'));
    noStats();
    expect(reads, 0);
    await press(find.text('Photos'));
    stats('1 selected', '10 B');
    await press(byKey('lazy-check-album'));
    noStats();
    await press(byKey('lazy-check-album'));
    stats('1 selected', '10 B');
    expect(reads, 1);
    await press(find.text('Clips'));
    stats('2 selected', '40 B');
    await press(byKey('lazy-check-2'));
    stats('1 selected', '10 B');
    await press(find.text('Photos'));
    stats('1 selected', '10 B');
    await press(byKey('resolve-tree-filter-image'));
    stats('1 selected', '10 B');
    expect(reads, 2);
    expect((await source.tree!.collect((_) => true)).map((f) => f.name), ['a.PNG']);
    await press(find.text('Photos'));
    await press(find.text('Load More'));
    stats('1 / 4 selected', '10 B');
    expect(tester.widget<shad.Checkbox>(byKey('lazy-check-3')).state, shad.CheckboxState.unchecked);
    expect((await source.tree!.collect((_) => true)).map((f) => f.name), ['a.PNG']);
    await press(byKey('resolve-tree-filter-image'));
    stats('2 / 4 selected', '50 B');
    await press(byKey('resolve-tree-filter-audio'));
    stats('3 / 4 selected', '100 B');
    await press(find.byType(shad.Checkbox).first);
    stats('4 / 4 selected', '130 B');
    await press(byKey('lazy-check-1'));
    stats('3 / 4 selected', '120 B');
    final album = byKey('lazy-check-album');
    expect(tester.widget<shad.Checkbox>(album).state, shad.CheckboxState.indeterminate);
    await press(byKey('lazy-check-2'));
    await press(byKey('lazy-check-3'));
    stats('1 / 4 selected', '50 B');
    expect(tester.widget<shad.Checkbox>(album).state, shad.CheckboxState.unchecked);
    await press(album);
    stats('4 / 4 selected', '130 B');
    expect(tester.widget<shad.Checkbox>(album).state, shad.CheckboxState.checked);
    expect(reads, 3);
    await press(byKey('resolve-cancel-button'));
  });

  for (final width in [320.0, 720.0, 1024.0]) {
    testWidgets('lazy folders fetch pages on expansion and finish on submit at $width', (tester) async {
      final source = pending('repo');
      final pages = <Map<String, dynamic>>[];
      final walks = <Map<String, dynamic>>[];
      CreateTaskBatch? submitted;
      Map<String, dynamic> file(int index) => {
        'name': '$index.go',
        'path': 'pkg',
        'index': index,
        'req': {'url': 'https://example.com/$index.go'},
      };
      final registry = CapabilityRegistry(createAppCapabilityCodecs())
        ..bind(
          GopeedMethods.resolve,
          (_) => ResolveResult.fromJson({
            'previewId': 'p1',
            'res': {
              'name': 'gopeed',
              'files': null,
              'lazyFiles': {
                'items': [
                  {'name': 'pkg', 'folderId': 'd1'},
                ],
                'nextCursor': 'r1',
              },
            },
          }),
        )
        ..bind(GopeedMethods.loadFiles, (req) {
          pages.add(req);
          if (req['cursor'] == 'r1') {
            return {
              'items': [
                {'name': 'other', 'folderId': 'd2'},
              ],
            };
          }
          return {
            'items': [file(0)],
            'nextCursor': 'f1',
          };
        })
        ..bind(GopeedMethods.loadSelection, (req) {
          walks.add(req);
          return req['cursor'] == null
              ? {
                  'files': [file(0)],
                  'nextCursor': 's1',
                }
              : {
                  'files': [file(1)],
                };
        })
        ..bind(GopeedMethods.releasePreview, (_) => const RpcUnit())
        ..bind(GopeedMethods.createTaskBatch, (batch) {
          submitted = batch;
          return CreateTaskBatchResult(taskIds: ['t1', 't2']);
        });
      await open(tester, [source], registry, width: width);
      await tester.pumpAndSettle();
      expect(find.byKey(const ValueKey('resolve-tree-selection-stats')), findsNothing);
      await tester.tap(find.byKey(const ValueKey('lazy-check-d1')));
      await tester.pumpAndSettle();
      expect(find.byKey(const ValueKey('resolve-tree-selection-stats')), findsNothing);
      expect(find.byKey(const ValueKey('resolve-tree-selected-size')), findsNothing);
      expect(tester.widget<AppLoadingButton>(find.byKey(const ValueKey('resolve-create-button'))).onPressed, isNotNull);
      expect(pages, isEmpty);
      expect(walks, isEmpty);
      await tester.tap(find.text('Load More'));
      await tester.pumpAndSettle();
      expect(find.text('other'), findsOneWidget);
      await tester.tap(find.text('pkg'));
      await tester.pumpAndSettle();
      expect(pages, [
        {'previewId': 'p1', 'cursor': 'r1'},
        {'previewId': 'p1', 'folderId': 'd1'},
      ]);
      expect(find.text('0.go'), findsOneWidget);
      expect(find.text('1.go'), findsNothing);
      expect(find.text('1 selected'), findsOneWidget);
      expect(find.byKey(const ValueKey('resolve-tree-selected-size')), findsNothing);
      expect(walks, isEmpty);
      await tester.tap(find.byKey(const ValueKey('resolve-create-button')));
      await tester.pumpAndSettle();
      expect(walks, [
        {
          'previewId': 'p1',
          'selection': {
            'root': false,
            'folders': [
              {'folderId': 'd1', 'selected': true},
            ],
            'files': [],
          },
        },
        {'previewId': 'p1', 'cursor': 's1'},
      ]);
      expect(submitted!.groupName, 'gopeed');
      expect(submitted!.reqs!.map((i) => i.opts!.path), ['pkg', 'pkg']);
      expect(submitted!.reqs!.map((i) => i.opts!.name), ['0.go', '1.go']);
    });
  }
}
