import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:gopeed/api/model/create_task_batch.dart';
import 'package:gopeed/api/model/downloader_config.dart';
import 'package:gopeed/core/capabilities/app_capabilities.dart';
import 'package:gopeed/core/capabilities/capability_rpc.dart';
import 'package:gopeed/core/capabilities/gopeed_capability.dart';
import 'package:gopeed/core/capabilities/storage_capability.dart';
import 'package:gopeed/features/tasks/presentation/pages/create_task_window_page.dart';
import 'package:gopeed/shared/services/download_directory_picker.dart';
import 'package:gopeed/shared/theme/app_component_themes.dart';
import 'package:gopeed/shared/theme/app_theme.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

void main() {
  late DownloaderConfig config;
  late List<String> savedRecent;
  late List<CreateTaskBatch> submitted;

  setUp(() {
    config = DownloaderConfig(downloadDir: '/downloads')..extra.defaultDirectDownload = true;
    savedRecent = [];
    submitted = [];
  });

  Future<void> pumpPage(WidgetTester tester, {bool failCreate = false}) async {
    tester.view.physicalSize = const Size(1024, 900);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final registry = CapabilityRegistry(createAppCapabilityCodecs())
      ..bind(GopeedMethods.getConfig, (_) => DownloaderConfig.fromJson(config.toJson()))
      ..bind(GopeedMethods.patchConfig, (next) {
        config.downloadDir = next['downloadDir'] as String;
        return const RpcUnit();
      })
      ..bind(GopeedMethods.createTaskBatch, (batch) {
        if (failCreate) throw Exception('disk full');
        submitted.add(batch);
        return CreateTaskBatchResult(taskIds: ['created-task']);
      })
      ..bind(StorageMethods.saveCreateHistory, (_) => const RpcUnit())
      ..bind(StorageMethods.saveRecentDownloadDirectory, (directory) {
        savedRecent.add(directory);
        return const RpcUnit();
      });
    final capabilities = AppCapabilities(LocalCapabilityInvoker(registry));
    final router = GoRouter(
      initialLocation: '/create',
      routes: [
        GoRoute(path: '/', builder: (_, _) => const SizedBox()),
        GoRoute(path: '/create', builder: (_, _) => const CreateTaskWindowPage()),
      ],
    );
    addTearDown(router.dispose);
    await tester.pumpWidget(
      ProviderScope(
        overrides: [appCapabilitiesProvider.overrideWithValue(capabilities)],
        child: shad.ShadcnApp.router(
          theme: AppTheme.light(),
          materialTheme: AppTheme.materialLight(),
          builder: (context, child) => AppComponentThemes(child: child ?? const SizedBox.shrink()),
          routerConfig: router,
        ),
      ),
    );
    await tester.pumpAndSettle();
  }

  Future<void> openRecentMenu(WidgetTester tester) async {
    await tester.tap(find.byKey(const ValueKey('create-task-recent-directories-button')));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 300));
  }

  String fieldText(WidgetTester tester, String key) {
    final editable = find.descendant(of: find.byKey(ValueKey(key)), matching: find.byType(EditableText));
    return tester.widget<EditableText>(editable).controller.text;
  }

  String itemText(WidgetTester tester, int index) => tester
      .widget<Text>(
        find.descendant(of: find.byKey(ValueKey('create-task-recent-directory-$index')), matching: find.byType(Text)),
      )
      .data!;

  testWidgets('the create dialog dropdown lists recent directories newest first without duplicates and caps at ten', (
    tester,
  ) async {
    config.extra.recentDownloadDirectories = [
      '  /first  ',
      '/second',
      '/first',
      '',
      for (var index = 0; index < 12; index++) '/extra-$index',
    ];
    await pumpPage(tester);
    await openRecentMenu(tester);

    expect(find.byKey(const ValueKey('create-task-recent-directory-0')), findsOneWidget);
    expect(find.byKey(const ValueKey('create-task-recent-directory-9')), findsOneWidget);
    expect(find.byKey(const ValueKey('create-task-recent-directory-10')), findsNothing);
    expect(itemText(tester, 0), '/first');
    expect(itemText(tester, 1), '/second');
    expect(itemText(tester, 2), '/extra-0');
    expect(itemText(tester, 9), '/extra-7');
    expect(tester.takeException(), isNull);
  });

  testWidgets('selecting a recent directory fills the field as an explicit choice and highlights its category', (
    tester,
  ) async {
    config
      ..extra.recentDownloadDirectories = ['/other/Program', '/tmp/old']
      ..categories = [DownloadCategory(name: 'Program', path: '/other/Program')];
    await pumpPage(tester);

    await openRecentMenu(tester);
    await tester.tap(find.byKey(const ValueKey('create-task-recent-directory-0')));
    await tester.pumpAndSettle();

    expect(fieldText(tester, 'create-task-directory-input'), '/other/Program');
    final checkbox = find.byKey(const ValueKey('create-task-remember-download-directory-checkbox'));
    expect(tester.widget<shad.Checkbox>(checkbox).onChanged, isNotNull);
    expect(tester.widget<shad.Checkbox>(checkbox).state, shad.CheckboxState.checked);
    final category = find.byKey(const ValueKey('create-task-category-0'));
    expect(
      find.descendant(
        of: category,
        matching: find.byWidgetPredicate((widget) => widget is Semantics && widget.properties.selected == true),
      ),
      findsOneWidget,
    );

    await tester.enterText(find.byKey(const ValueKey('create-task-url-input')), 'https://example.com/setup.exe');
    await tester.tap(find.byKey(const ValueKey('create-task-confirm-button')));
    await tester.pumpAndSettle();

    expect(submitted, hasLength(1));
    final options = submitted.single.reqs!.single.opts!;
    expect(options.path, '/other/Program');
    expect(options.skipAutoCategorize, isTrue);
    expect(options.asDefaultPath, isTrue);
    expect(savedRecent, ['/other/Program']);
    expect(config.downloadDir, '/other/Program');
    expect(tester.takeException(), isNull);
  });

  testWidgets('the browse entry keeps using the existing directory picker', (tester) async {
    DownloadDirectoryPicker.debugPlatformOverride = TargetPlatform.android;
    DownloadDirectoryPicker.debugAndroidLocationsLoader = () async => {'application': '/app', 'downloads': '/public'};
    DownloadDirectoryPicker.debugDownloadsPreparer = (path) async => path;
    addTearDown(() {
      DownloadDirectoryPicker.debugPlatformOverride = null;
      DownloadDirectoryPicker.debugAndroidLocationsLoader = null;
      DownloadDirectoryPicker.debugDownloadsPreparer = null;
    });
    config.extra.recentDownloadDirectories = ['/tmp/old'];
    await pumpPage(tester);

    await openRecentMenu(tester);
    await tester.tap(find.byKey(const ValueKey('create-task-recent-directories-browse')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('android-downloads-directory-option')));
    await tester.pumpAndSettle();

    expect(fieldText(tester, 'create-task-directory-input'), '/public');
    final checkbox = find.byKey(const ValueKey('create-task-remember-download-directory-checkbox'));
    expect(tester.widget<shad.Checkbox>(checkbox).onChanged, isNotNull);
    expect(tester.takeException(), isNull);
  });

  testWidgets('manual editing stays available and an empty history only shows an empty state', (tester) async {
    await pumpPage(tester);

    await tester.enterText(find.byKey(const ValueKey('create-task-directory-input')), '/manual/dir');
    await tester.pumpAndSettle();
    expect(fieldText(tester, 'create-task-directory-input'), '/manual/dir');

    await openRecentMenu(tester);
    expect(find.byKey(const ValueKey('recent-download-directories-empty')), findsOneWidget);
    expect(find.byKey(const ValueKey('create-task-recent-directories-browse')), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('a successful submission records the trimmed final directory', (tester) async {
    await pumpPage(tester);
    await tester.enterText(find.byKey(const ValueKey('create-task-url-input')), 'https://example.com/setup.exe');
    await tester.enterText(find.byKey(const ValueKey('create-task-directory-input')), '  /chosen  ');
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('create-task-confirm-button')));
    await tester.pumpAndSettle();

    expect(submitted, hasLength(1));
    expect(submitted.single.reqs!.single.opts!.path, '/chosen');
    expect(savedRecent, ['/chosen']);
    expect(tester.takeException(), isNull);
  });

  testWidgets('a failed submission does not record the directory', (tester) async {
    await pumpPage(tester, failCreate: true);
    await tester.enterText(find.byKey(const ValueKey('create-task-url-input')), 'https://example.com/setup.exe');
    await tester.enterText(find.byKey(const ValueKey('create-task-directory-input')), '/chosen');
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('create-task-confirm-button')));
    await tester.pumpAndSettle();

    expect(savedRecent, isEmpty);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox());
    await tester.pump(const Duration(seconds: 6));
  });
}
