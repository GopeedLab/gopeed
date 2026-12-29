import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:gopeed/api/model/downloader_config.dart';
import 'package:gopeed/app/application/app_auto_shutdown_controller.dart';
import 'package:gopeed/app/application/app_platform_controller.dart';
import 'package:gopeed/app/application/app_runtime_controller.dart';
import 'package:gopeed/core/common/api_server_state.dart';
import 'package:gopeed/core/common/start_config.dart';
import 'package:gopeed/features/settings/application/settings_controller.dart';
import 'package:gopeed/features/settings/presentation/pages/settings_page.dart';
import 'package:gopeed/shared/theme/app_component_themes.dart';
import 'package:gopeed/shared/theme/app_theme.dart';
import 'package:gopeed/util/log_util.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

void main() {
  setUpAll(initLogger);

  const switchKey = ValueKey('auto-close-when-all-tasks-done-switch');
  final finder = find.byKey(switchKey);

  Future<GoRouter> pumpSession(
    WidgetTester tester, {
    bool legacyPersisted = false,
  }) async {
    final router = GoRouter(
      initialLocation: '/settings/downloads',
      routes: [
        GoRoute(path: '/settings', builder: (context, state) => const SettingsPage()),
        GoRoute(
          path: '/settings/:section',
          builder: (context, state) => SettingsPage(sectionKey: state.pathParameters['section']),
        ),
        GoRoute(path: '/tasks', builder: (context, state) => const Center(child: Text('Task list'))),
      ],
    );
    addTearDown(router.dispose);
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          appRuntimeControllerProvider.overrideWith(_FakeRuntimeController.new),
          appPlatformControllerProvider.overrideWith(_FakePlatformController.new),
          settingsControllerProvider.overrideWith(() => _FakeSettingsController(legacyPersisted: legacyPersisted)),
        ],
        child: shad.ShadcnApp.router(
          theme: AppTheme.light(),
          materialTheme: AppTheme.materialLight(),
          builder: (context, child) => AppComponentThemes(child: child ?? const SizedBox.shrink()),
          routerConfig: router,
        ),
      ),
    );
    await tester.pumpAndSettle();
    return router;
  }

  testWidgets(
    'auto quit switch explains its session scope and survives navigation, config saves and tray-like rebuilds',
    (tester) async {
      await _setDesktopSize(tester);
      final router = await pumpSession(tester);

      expect(finder, findsOneWidget);
      expect(tester.widget<shad.Switch>(finder).value, isFalse);
      expect(find.text('Quit when all downloads finish'), findsOneWidget);
      expect(
        find.text('Applies only to this session. The switch resets when you restart Gopeed.'),
        findsOneWidget,
      );

      await tester.ensureVisible(finder);
      await tester.tap(finder);
      await tester.pumpAndSettle();
      expect(tester.widget<shad.Switch>(finder).value, isTrue);

      // Navigate to another settings section and back.
      router.go('/settings/advanced');
      await tester.pumpAndSettle();
      router.go('/settings/downloads');
      await tester.pumpAndSettle();
      expect(tester.widget<shad.Switch>(finder).value, isTrue);

      // Unmount SettingsPage entirely (e.g. going back to the task list), then return.
      router.go('/tasks');
      await tester.pumpAndSettle();
      router.go('/settings/downloads');
      await tester.pumpAndSettle();
      expect(tester.widget<shad.Switch>(finder).value, isTrue);

      // Save an unrelated configuration change; the switch must not reset.
      final element = tester.element(finder);
      final container = ProviderScope.containerOf(element);
      await container.read(settingsControllerProvider.notifier).save(
        DownloaderConfig()..extra.desktopNotification = false,
      );
      await tester.pumpAndSettle();
      expect(tester.widget<shad.Switch>(finder).value, isTrue);
      expect(container.read(autoShutdownSessionProvider), isTrue);

      // Simulate a manual turn-off and back on, then keep it enabled until the app exits.
      await tester.ensureVisible(finder);
      await tester.pumpAndSettle();
      await tester.tap(finder);
      await tester.pumpAndSettle();
      expect(tester.widget<shad.Switch>(finder).value, isFalse);
      await tester.tap(finder);
      await tester.pumpAndSettle();
      expect(tester.widget<shad.Switch>(finder).value, isTrue);

      // Unmount the whole widget tree and mount a fresh ProviderScope: a new
      // app session always starts with the switch off, even if an older config
      // file still carries a persisted true value.
      await tester.pumpWidget(const SizedBox.shrink());
      await tester.pumpAndSettle();
      final router2 = await pumpSession(tester, legacyPersisted: true);
      expect(router2, isNot(router));
      expect(finder, findsOneWidget);
      expect(tester.widget<shad.Switch>(finder).value, isFalse);
    },
  );
}

Future<void> _setDesktopSize(WidgetTester tester) async {
  tester.view.physicalSize = const Size(1280, 960);
  tester.view.devicePixelRatio = 1;
  addTearDown(() {
    tester.view.resetPhysicalSize();
    tester.view.resetDevicePixelRatio();
  });
}

class _FakeRuntimeController extends AppRuntimeController {
  @override
  Future<AppRuntimeState> build() async {
    final startConfig = StartConfig()
      ..network = 'tcp'
      ..address = '127.0.0.1:9999'
      ..apiEnable = true
      ..apiToken = ''
      ..storage = 'bolt'
      ..storageDir = ''
      ..refreshInterval = 0;
    return AppRuntimeState(
      startConfig: startConfig,
      apiServerState: ApiServerState.fromJson({}),
      downloaderConfig: DownloaderConfig(),
    );
  }
}

class _FakePlatformController extends AppPlatformController {
  @override
  Future<AppPlatformState> build() async => const AppPlatformState(started: true);
}

class _FakeSettingsController extends SettingsController {
  _FakeSettingsController({this.legacyPersisted = false});

  final bool legacyPersisted;

  @override
  Future<SettingsState> build() async {
    final json = DownloaderConfig().toJson();
    if (legacyPersisted) {
      (json['extra'] as Map<String, dynamic>)['autoCloseWhenAllTasksDone'] = true;
    }
    return SettingsState(config: DownloaderConfig.fromJson(json));
  }

  @override
  Future<SettingsSaveResult> save(DownloaderConfig config) async {
    expect(config.toJson()['extra'], isNot(contains('autoCloseWhenAllTasksDone')));
    state = AsyncData(SettingsState(config: config));
    return const SettingsSaveResult(btRestartRequired: false);
  }
}
