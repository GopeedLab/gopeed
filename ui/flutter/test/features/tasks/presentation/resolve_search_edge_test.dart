import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/api/model/options.dart';
import 'package:gopeed/api/model/request.dart';
import 'package:gopeed/api/model/resolve_result.dart';
import 'package:gopeed/api/model/resource.dart';
import 'package:gopeed/features/tasks/application/pending_download.dart';
import 'package:gopeed/features/tasks/presentation/widgets/resolve_file_tree.dart';
import 'package:gopeed/shared/theme/app_theme.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

PendingDownload _source(String id) => PendingDownload(
  id: id,
  request: Request(url: 'https://example.com/$id'),
  options: Options(),
);

Future<StateSetter> _showTree(WidgetTester tester, List<PendingDownload> sources) async {
  late StateSetter refresh;
  await tester.pumpWidget(
    shad.ShadcnApp(
      theme: AppTheme.light(),
      materialTheme: AppTheme.materialLight(),
      home: StatefulBuilder(
        builder: (context, setState) {
          refresh = setState;
          return ResolveFileTree(
            sources: List.of(sources),
            onSelectionChanged: (selection) => setState(() {
              for (final source in sources) {
                source.selected
                  ..clear()
                  ..addAll([
                    for (final (id, index) in selection)
                      if (id == source.id) index,
                  ]);
              }
            }),
          );
        },
      ),
    ),
  );
  return refresh;
}

Future<void> _search(WidgetTester tester, String query) async {
  await tester.enterText(find.byKey(const ValueKey('resolve-search-input')), query);
  await tester.pump(const Duration(milliseconds: 300));
}

void main() {
  testWidgets('a late result uses the active search and keeps identical source names independent', (tester) async {
    ResolveResult bundle() => ResolveResult(
      res: Resource(
        name: 'bundle',
        files: [
          FileInfo(name: 'clip.mp4'),
          FileInfo(name: 'notes.txt'),
        ],
      ),
    );
    final first = _source('first')
      ..result = bundle()
      ..selected.addAll([0, 1]);
    final lateSource = _source('second');
    final failed = _source('failed')..resolveError = 'Unavailable';
    final refresh = await _showTree(tester, [first, lateSource, failed]);
    await _search(tester, 'CLIP');
    expect(find.text(lateSource.request.url), findsOneWidget);
    expect(find.text(failed.request.url), findsOneWidget);
    await tester.tap(find.byKey(const ValueKey('resolve-check-folder:first')));
    await tester.pump();
    expect(first.selected, {1});

    refresh(() {
      lateSource.result = bundle();
      lateSource.selected.addAll([0, 1]);
    });
    await tester.pumpAndSettle();
    expect(find.text('clip.mp4'), findsNWidgets(2));
    expect(find.text('notes.txt'), findsNothing);
    await tester.tap(find.byKey(const ValueKey('resolve-check-file:second:0')));
    await tester.pumpAndSettle();
    expect(first.selected, {1});
    expect(lateSource.selected, {1});
  });

  testWidgets('a deep match is visible after an empty result, even below initially collapsed folders', (tester) async {
    final source = _source('archive')
      ..result = ResolveResult(
        res: Resource(
          name: 'archive',
          files: [
            FileInfo(path: 'one/two/three', name: 'Leaf.txt'),
            FileInfo(path: 'Leaf', name: 'other.txt'),
          ],
        ),
      )
      ..selected.add(1);
    await _showTree(tester, [source]);
    await _search(tester, 'absent');
    expect(find.text('archive'), findsNothing);
    await _search(tester, 'leaf');
    await tester.pumpAndSettle();
    expect(find.text('three'), findsOneWidget);
    expect(find.text('Leaf.txt'), findsOneWidget);
    expect(find.text('other.txt'), findsNothing);
    expect(source.selected, {1});
  });

  testWidgets('search ignores row errors and preserves the sort and collapsed folders', (tester) async {
    final source = _source('docs')
      ..result = ResolveResult(
        res: Resource(
          files: [
            FileInfo(name: 'z.txt'),
            FileInfo(name: 'a.txt'),
            FileInfo(name: 'deep.txt', path: 'folder'),
          ],
        ),
      )
      ..rowErrors[0] = 'unavailable';
    await _showTree(tester, [source]);
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('resolve-tree-sort-name-asc')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('resolve-tree-node-expand-folder:docs:folder')));
    await tester.pumpAndSettle();
    expect(find.text('deep.txt'), findsNothing);
    await _search(tester, 'unavailable');
    expect(find.text('No matching files found'), findsOneWidget);
    await _search(tester, '.txt');
    await tester.pumpAndSettle();
    expect(find.text('deep.txt'), findsOneWidget);
    await _search(tester, '');
    await tester.pumpAndSettle();
    expect(find.text('deep.txt'), findsNothing);
    expect(tester.getTopLeft(find.text('a.txt')).dy, lessThan(tester.getTopLeft(find.textContaining('z.txt')).dy));
  });

  testWidgets('type shortcuts replace only visible selections while searching', (tester) async {
    final source = _source('media')
      ..result = ResolveResult(
        res: Resource(
          files: [
            FileInfo(name: 'show.mp4'),
            FileInfo(name: 'show.mp3'),
            FileInfo(name: 'hidden.txt'),
            FileInfo(name: 'hidden.mp4'),
          ],
        ),
      )
      ..selected.addAll([1, 2]);
    await _showTree(tester, [source]);
    await _search(tester, 'show');
    final video = find.byKey(const ValueKey('resolve-tree-filter-video'));
    await tester.tap(video);
    await tester.pumpAndSettle();
    expect(source.selected, {0, 2});
    await tester.tap(video);
    await tester.pumpAndSettle();
    expect(source.selected, {2});
    await _search(tester, '');
    expect(find.text('hidden.mp4'), findsOneWidget);
    expect(source.selected, {2});
  });
}
