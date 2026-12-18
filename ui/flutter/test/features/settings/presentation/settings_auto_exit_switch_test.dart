import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

import 'package:gopeed/api/model/downloader_config.dart';
import 'package:gopeed/app/application/app_platform_controller.dart';
import 'package:gopeed/app/application/app_runtime_controller.dart';
import 'package:gopeed/core/common/api_server_state.dart';
import 'package:gopeed/core/common/start_config.dart';
import 'package:gopeed/features/settings/application/settings_controller.dart';
import 'package:gopeed/features/settings/presentation/pages/settings_page.dart';
import 'package:gopeed/shared/theme/app_theme.dart';

void main() {
  testWidgets('auto exit switch toggles the persisted setting', (tester) async {
    tester.view.physicalSize = const Size(1024, 900);
    tester.view.devicePixelRatio = 1;
    addTearDown(() {
      tester.view.resetPhysicalSize();
      tester.view.resetDevicePixelRatio();
    });
    final settingsController = _RecordingSettingsController();
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          appRuntimeControllerProvider.overrideWith(_FakeRuntimeController.new),
          appPlatformControllerProvider.overrideWith(_FakePlatformController.new),
          settingsControllerProvider.overrideWith(() => settingsController),
        ],
        child: const _SettingsDownloadsApp(),
      ),
    );
    await tester.pumpAndSettle();

    final toggle = find.byKey(const ValueKey('auto-exit-when-all-done-switch'));
    expect(toggle, findsOneWidget);
    expect(tester.widget<shad.Switch>(toggle).value, isFalse);
    await tester.ensureVisible(toggle);
    await tester.tap(toggle);
    await tester.pumpAndSettle();
    expect(tester.widget<shad.Switch>(toggle).value, isTrue);
    expect(settingsController.saved?.autoExitWhenAllDone, isTrue);

    await tester.tap(toggle);
    await tester.pumpAndSettle();
    expect(tester.widget<shad.Switch>(toggle).value, isFalse);
    expect(settingsController.saved?.autoExitWhenAllDone, isFalse);
    expect(tester.takeException(), isNull);
  });
}

class _SettingsDownloadsApp extends StatefulWidget {
  const _SettingsDownloadsApp();

  @override
  State<_SettingsDownloadsApp> createState() => _SettingsDownloadsAppState();
}

class _SettingsDownloadsAppState extends State<_SettingsDownloadsApp> {
  late final GoRouter _router;

  @override
  void initState() {
    super.initState();
    _router = GoRouter(
      initialLocation: '/settings/downloads',
      routes: [
        GoRoute(
          path: '/settings',
          builder: (context, state) => const SettingsPage(),
          routes: [
            GoRoute(
              path: ':section',
              builder: (context, state) => SettingsPage(sectionKey: state.pathParameters['section']),
            ),
          ],
        ),
      ],
    );
  }

  @override
  void dispose() {
    _router.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return shad.ShadcnApp.router(
      theme: AppTheme.light(),
      materialTheme: AppTheme.materialLight(),
      builder: (context, child) {
        final content = child ?? const SizedBox.shrink();
        final mediaQuery = MediaQuery.maybeOf(context);
        if (mediaQuery == null) return content;
        return MediaQuery(data: mediaQuery.copyWith(disableAnimations: true), child: content);
      },
      routerConfig: _router,
    );
  }
}

class _RecordingSettingsController extends SettingsController {
  DownloaderConfig? saved;

  @override
  Future<SettingsState> build() async => SettingsState(config: DownloaderConfig());

  @override
  Future<SettingsSaveResult> save(DownloaderConfig config) async {
    saved = DownloaderConfig.fromJson(config.toJson());
    state = AsyncValue.data(SettingsState(config: config));
    return const SettingsSaveResult(btRestartRequired: false);
  }
}

class _FakeRuntimeController extends AppRuntimeController {
  @override
  Future<AppRuntimeState> build() async => AppRuntimeState(
    startConfig: StartConfig()
      ..network = 'tcp'
      ..address = '127.0.0.1:9999'
      ..apiEnable = true
      ..apiToken = ''
      ..storage = 'bolt'
      ..storageDir = ''
      ..refreshInterval = 0,
    apiServerState: const ApiServerState(
      enabled: false,
      mcpEnabled: false,
      running: false,
      network: '',
      address: '',
      runningPort: 0,
      pendingApply: false,
      lastError: '',
    ),
    downloaderConfig: DownloaderConfig(),
  );
}

class _FakePlatformController extends AppPlatformController {
  @override
  Future<AppPlatformState> build() async => const AppPlatformState(started: true);
}
