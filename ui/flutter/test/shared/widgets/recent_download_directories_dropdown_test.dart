import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/shared/theme/app_theme.dart';
import 'package:gopeed/shared/widgets/recent_download_directories_dropdown.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

void main() {
  Future<void> pumpDropdown(
    WidgetTester tester, {
    required List<String> directories,
    ValueChanged<String>? onSelected,
    VoidCallback? onBrowse,
  }) async {
    await tester.pumpWidget(
      shad.ShadcnApp(
        theme: AppTheme.light(),
        materialTheme: AppTheme.materialLight(),
        home: Center(
          child: RecentDownloadDirectoriesDropdown(
            buttonKey: const ValueKey('recent-button'),
            directories: directories,
            onSelected: onSelected ?? (_) {},
            onBrowse: onBrowse,
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();
  }

  Future<void> openDropdown(WidgetTester tester) async {
    await tester.tap(find.byKey(const ValueKey('recent-button')));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 300));
  }

  testWidgets('lists directories trimmed, deduplicated, newest first and capped at ten', (tester) async {
    await pumpDropdown(
      tester,
      directories: ['  /a  ', '/b', '/a', '', '   ', for (var index = 0; index < 12; index++) '/extra-$index'],
    );
    await openDropdown(tester);

    expect(find.byKey(const ValueKey('recent-download-directory-0')), findsOneWidget);
    expect(find.byKey(const ValueKey('recent-download-directory-9')), findsOneWidget);
    expect(find.byKey(const ValueKey('recent-download-directory-10')), findsNothing);
    String itemText(int index) => tester
        .widget<Text>(
          find.descendant(of: find.byKey(ValueKey('recent-download-directory-$index')), matching: find.byType(Text)),
        )
        .data!;
    expect(itemText(0), '/a');
    expect(itemText(1), '/b');
    expect(itemText(2), '/extra-0');
    expect(itemText(9), '/extra-7');
    expect(find.text('/extra-8'), findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('selecting a directory reports it and closes the popover', (tester) async {
    String? selected;
    await pumpDropdown(tester, directories: ['/recent/one', '/recent/two'], onSelected: (value) => selected = value);
    await openDropdown(tester);

    await tester.tap(find.byKey(const ValueKey('recent-download-directory-1')));
    await tester.pumpAndSettle();

    expect(selected, '/recent/two');
    expect(find.byKey(const ValueKey('recent-download-directory-0')), findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('browse entry is offered after history and closes the popover', (tester) async {
    var browsed = 0;
    await pumpDropdown(tester, directories: ['/recent/one'], onBrowse: () => browsed++);
    await openDropdown(tester);

    final browse = find.byKey(const ValueKey('recent-download-directories-browse'));
    expect(browse, findsOneWidget);
    await tester.tap(browse);
    await tester.pumpAndSettle();

    expect(browsed, 1);
    expect(find.byKey(const ValueKey('recent-download-directory-0')), findsNothing);
    expect(tester.takeException(), isNull);
  });

  testWidgets('empty history shows an empty state and keeps the browse entry', (tester) async {
    var browsed = 0;
    await pumpDropdown(tester, directories: const [], onBrowse: () => browsed++);
    await openDropdown(tester);

    expect(find.byKey(const ValueKey('recent-download-directories-empty')), findsOneWidget);
    expect(find.text('No recent directories'), findsOneWidget);
    expect(find.byKey(const ValueKey('recent-download-directory-0')), findsNothing);
    await tester.tap(find.byKey(const ValueKey('recent-download-directories-browse')));
    await tester.pumpAndSettle();
    expect(browsed, 1);
    expect(tester.takeException(), isNull);
  });
}
