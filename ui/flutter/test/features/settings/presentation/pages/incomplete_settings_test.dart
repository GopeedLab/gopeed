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
import 'package:gopeed/shared/theme/app_component_themes.dart';
import 'package:gopeed/shared/theme/app_theme.dart';
import 'package:gopeed/shared/widgets/app_text_field.dart';

class _IncompleteSettingsController extends SettingsController {
  @override
  Future<SettingsState> build() async => SettingsState(config: DownloaderConfig());

  @override
  Future<SettingsSaveResult> save(DownloaderConfig config) async {
    state = AsyncValue.data(SettingsState(config: DownloaderConfig.fromJson(config.toJson())));
    return const SettingsSaveResult(btRestartRequired: false);
  }
}

class _IncompleteRuntimeController extends AppRuntimeController {
  @override
  Future<AppRuntimeState> build() async {
    final cfg = StartConfig()
      ..network = 'tcp'
      ..address = '127.0.0.1:9999'
      ..apiEnable = true
      ..apiToken = ''
      ..storage = 'bolt'
      ..storageDir = ''
      ..refreshInterval = 0;
    return AppRuntimeState(
      startConfig: cfg,
      apiServerState: const ApiServerState(
        enabled: true,
        mcpEnabled: false,
        running: true,
        network: 'tcp',
        address: '127.0.0.1:9999',
        runningPort: 9999,
        pendingApply: false,
        lastError: '',
      ),
      downloaderConfig: DownloaderConfig(),
    );
  }
}

class _IncompletePlatformController extends AppPlatformController {
  @override
  Future<AppPlatformState> build() async => const AppPlatformState(started: true);
}

class _SettingsApp extends StatefulWidget {
  const _SettingsApp();

  @override
  State<_SettingsApp> createState() => _SettingsAppState();
}

class _SettingsAppState extends State<_SettingsApp> {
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
        final content = AppComponentThemes(child: child ?? const SizedBox.shrink());
        final mediaQuery = MediaQuery.maybeOf(context);
        if (mediaQuery == null) return content;
        return MediaQuery(data: mediaQuery.copyWith(disableAnimations: true), child: content);
      },
      routerConfig: _router,
    );
  }
}

void main() {
  testWidgets('settings can enable incomplete downloads and edit folder and extension', (tester) async {
    await tester.binding.setSurfaceSize(const Size(1280, 1000));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final settingsController = _IncompleteSettingsController();
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          appRuntimeControllerProvider.overrideWith(_IncompleteRuntimeController.new),
          appPlatformControllerProvider.overrideWith(_IncompletePlatformController.new),
          settingsControllerProvider.overrideWith(() => settingsController),
        ],
        child: const _SettingsApp(),
      ),
    );
    await tester.pumpAndSettle();

    final toggle = find.byKey(const ValueKey('incomplete-downloads-switch'));
    await tester.ensureVisible(toggle);
    await tester.pumpAndSettle();
    expect(find.byKey(const ValueKey('incomplete-download-dir-input')), findsNothing);

    await tester.tap(toggle);
    await tester.pumpAndSettle();

    final dirInput = find.byKey(const ValueKey('incomplete-download-dir-input'));
    final extensionInput = find.byKey(const ValueKey('incomplete-file-extension-input'));
    expect(dirInput, findsOneWidget);
    expect(extensionInput, findsOneWidget);
    expect(settingsController.state.requireValue.config.incomplete.enabled, isTrue);

    await tester.ensureVisible(dirInput);
    await tester.pumpAndSettle();
    await tester.enterText(dirInput, '/cache/incomplete');
    await tester.enterText(extensionInput, '.download');
    await tester.pump(const Duration(milliseconds: 800));

    final saved = settingsController.state.requireValue.config;
    expect(saved.incomplete.enabled, isTrue);
    expect(saved.incomplete.dir, '/cache/incomplete');
    expect(saved.incomplete.extension, '.download');
    expect(tester.widget<AppTextField>(dirInput).controller!.text, '/cache/incomplete');
    expect(tester.takeException(), isNull);
  });
}
