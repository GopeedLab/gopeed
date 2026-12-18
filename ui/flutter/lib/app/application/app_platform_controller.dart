import 'dart:async';
import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:launch_at_startup/launch_at_startup.dart';
import 'package:tray_manager/tray_manager.dart';
import 'package:url_launcher/url_launcher.dart';
import 'package:window_manager/window_manager.dart';

import '../../api/api.dart' as api;
import '../../api/model/downloader_config.dart';
import '../../api/model/request.dart';
import '../../api/model/task.dart' as api_task;
import '../../core/capabilities/app_capabilities.dart';
import '../../core/common/task_event.dart';
import '../../core/entry/app_startup_options.dart';
import '../../core/libgopeed_boot.dart';
import '../../core/utils/file_explorer.dart';
import '../../core/window/app_window_bootstrap.dart';
import '../../core/window/window_capability_transport.dart';
import '../../features/tasks/application/download_progress_window_controller.dart';
import '../../features/tasks/application/pending_update_task.dart';
import '../../features/tasks/domain/auto_exit_policy.dart';
import '../../l10n/l10n.dart';
import '../../shared/widgets/app_toast.dart';
import '../../util/package_info.dart';
import '../../util/updater.dart';
import '../../util/util.dart';
import '../../util/browser_extension_host/browser_extension_host.dart';
import '../../util/log_util.dart';
import '../../util/scheme_register/scheme_register.dart';
import '../rpc/host_rpc_service.dart';
import '../router/app_router.dart';
import 'app_runtime_controller.dart';

final appPlatformControllerProvider = AsyncNotifierProvider<AppPlatformController, AppPlatformState>(
  AppPlatformController.new,
);

class AppPlatformState {
  const AppPlatformState({
    this.started = false,
    this.launchAtStartup = false,
    this.updateStatus = AppUpdateStatus.idle,
    this.latestVersion,
    this.updateError,
  });

  final bool started;
  final bool launchAtStartup;
  final AppUpdateStatus updateStatus;
  final VersionInfo? latestVersion;
  final String? updateError;
}

enum AppUpdateStatus { idle, checking, upToDate, available, failed }

class AppPlatformController extends AsyncNotifier<AppPlatformState> with WindowListener, TrayListener {
  @protected
  bool get isDesktop => Util.isDesktop();

  bool _started = false;
  String? _trayLocaleConfig;
  WindowStateConfig? _windowStateAwaitingRestore;
  bool _updateInitialized = false;
  bool _launchAtStartup = false;
  bool _hideTaskbarEntry = false;
  final AutoExitPolicy _autoExitPolicy = AutoExitPolicy();
  StreamSubscription<TaskEvent>? _autoExitTaskSubscription;
  Timer? _autoExitTimer;
  bool _autoExitChecking = false;
  bool _autoExitTriggered = false;
  AppUpdateStatus _updateStatus = AppUpdateStatus.idle;
  VersionInfo? _latestVersion;
  String? _updateError;
  Future<VersionInfo?>? _checkUpdateFuture;
  late final void Function() _windowsResizeSave = Util.debounce(() async {
    final size = await windowManager.getSize();
    await ref.read(appRuntimeControllerProvider.notifier).updateExtraConfig((extra) {
      extra.windowState
        ..width = size.width
        ..height = size.height;
    });
  }, 500);

  @override
  Future<AppPlatformState> build() async {
    ref.listen(appRuntimeControllerProvider, (_, next) {
      unawaited(
        _handleRuntimeChange(next.value).catchError((Object error, StackTrace stackTrace) {
          if (ref.mounted) state = AsyncValue.error(error, stackTrace);
        }),
      );
    });
    ref.onDispose(() {
      if (!_started) return;
      _started = false;
      _autoExitTimer?.cancel();
      _autoExitTimer = null;
      unawaited(_autoExitTaskSubscription?.cancel());
      _autoExitTaskSubscription = null;
      windowManager.removeListener(this);
      trayManager.removeListener(this);
      unawaited(HostRpcService.instance.stop());
      unawaited(AppWindowCapabilityHost.instance.stop());
    });
    final runtime = ref.read(appRuntimeControllerProvider).value;
    if (runtime == null || kIsWeb) {
      return _snapshot();
    }
    if (!isDesktop) {
      _scheduleInitialUpdateCheck();
      return _snapshot();
    }
    if (_started) {
      return _snapshot();
    }
    await _start();
    _scheduleInitialUpdateCheck();
    return _snapshot();
  }

  Future<void> _handleRuntimeChange(AppRuntimeState? runtime) async {
    if (runtime == null || kIsWeb) return;
    if (!isDesktop) {
      _scheduleInitialUpdateCheck();
      return;
    }
    if (!_started) {
      await _start();
      _scheduleInitialUpdateCheck();
      _emit();
      return;
    }
    await _updateTaskbarEntry(runtime.downloaderConfig.extra);
    if (_trayLocaleConfig != runtime.downloaderConfig.extra.locale) {
      await _initTray();
    }
  }

  void _scheduleInitialUpdateCheck() {
    if (_updateInitialized) return;
    _updateInitialized = true;
    Timer.run(() => unawaited(_initCheckUpdate()));
  }

  Future<void> _start() async {
    _started = true;
    final extra = ref.read(appRuntimeControllerProvider).value!.downloaderConfig.extra;
    // The window comes first: it must not stay hidden if a later step fails.
    windowManager.addListener(this);
    await _initMainWindow(extra);
    await windowManager.setPreventClose(true);
    await AppWindowCapabilityHost.instance.start(LocalAppCapabilities.instance.registry);
    await _initTray();
    await _initHostRpc();
    unawaited(_initDesktopIntegrations());
    await _initLaunchAtStartup();
    _initAutoExitWatch();
  }

  void _initAutoExitWatch() {
    final previousSubscription = _autoExitTaskSubscription;
    if (previousSubscription != null) unawaited(previousSubscription.cancel());
    _autoExitTaskSubscription = LibgopeedBoot.instance.taskEvents.listen((event) {
      if (event.type == TaskEventType.done) {
        _autoExitPolicy.noteTaskDone();
      }
    });
    _autoExitTimer?.cancel();
    _autoExitTimer = Timer.periodic(const Duration(seconds: 1), (_) => unawaited(_checkAutoExit()));
  }

  Future<void> _checkAutoExit() async {
    if (_autoExitTriggered || _autoExitChecking || !_started) return;
    final runtime = ref.read(appRuntimeControllerProvider).value;
    final enabled = runtime?.downloaderConfig.autoExitWhenAllDone ?? false;
    if (!enabled) {
      _autoExitPolicy.reset();
      return;
    }
    _autoExitChecking = true;
    try {
      final tasks = await ref.read(gopeedServiceProvider).getTasks(api_task.Status.values);
      if (!ref.mounted || _autoExitTriggered || !_started) return;
      final stillEnabled = ref.read(appRuntimeControllerProvider).value?.downloaderConfig.autoExitWhenAllDone ?? false;
      if (!stillEnabled) {
        _autoExitPolicy.reset();
        return;
      }
      if (!_autoExitPolicy.shouldAutoExit(enabled: true, tasks: tasks)) return;
      _autoExitTriggered = true;
      await _exit();
    } catch (error, stackTrace) {
      logger.w('auto exit task check failed', error, stackTrace);
    } finally {
      _autoExitChecking = false;
    }
  }

  Future<void> _initMainWindow(ExtraConfig extra) async {
    final options = ref.read(appStartupOptionsProvider);
    if (!AppWindowBootstrap.appliesStartupWindowMode) {
      await AppWindowBootstrap.restoreMainWindowState(extra.windowState, hidden: options.hidden);
      return;
    }
    await AppWindowBootstrap.mainWindowReady;
    final mode = extra.resolveStartupWindowMode();
    _hideTaskbarEntry = mode == StartupWindowMode.tray;
    await windowManager.setSkipTaskbar(_hideTaskbarEntry);
    switch (options.windowAction(mode)) {
      case StartupWindowAction.show:
        await AppWindowBootstrap.restoreMainWindowState(extra.windowState, hidden: true);
        await _showMainWindow();
        if (extra.windowState.isMaximized) await windowManager.maximize();
      case StartupWindowAction.minimize:
        // A minimized window ignores size changes and maximizing would restore
        // it, so its saved state waits for the first restore.
        _windowStateAwaitingRestore = extra.windowState;
        await windowManager.show(inactive: true);
        await windowManager.minimize();
      case StartupWindowAction.hide:
        await AppWindowBootstrap.restoreMainWindowState(extra.windowState, hidden: true);
    }
  }

  /// Applies a changed setting to the running app.
  Future<void> _updateTaskbarEntry(ExtraConfig extra) async {
    if (!AppWindowBootstrap.appliesStartupWindowMode) return;
    final hide = extra.resolveStartupWindowMode() == StartupWindowMode.tray;
    if (_hideTaskbarEntry == hide) return;
    _hideTaskbarEntry = hide;
    await windowManager.setSkipTaskbar(hide);
    // macOS hides the window while it changes the activation policy.
    await Future<void>.delayed(const Duration(milliseconds: 100));
    await _showMainWindow();
  }

  Future<void> _initTray() async {
    final localeConfig = ref.read(appRuntimeControllerProvider).value?.downloaderConfig.extra.locale ?? '';
    final locale = appLocalizationsFor(localeConfig);
    if (Util.isWindows()) {
      await trayManager.setIcon('assets/tray_icon/icon.ico');
    } else if (Util.isMacos()) {
      await trayManager.setIcon('assets/tray_icon/icon_mac.png', isTemplate: true);
    } else if (Platform.environment.containsKey('FLATPAK_ID') || Platform.environment.containsKey('SNAP')) {
      await trayManager.setIcon('com.gopeed.Gopeed');
    } else {
      await trayManager.setIcon('assets/tray_icon/icon.png');
    }

    final version = _safeVersionLabel(locale.version);
    final menu = Menu(
      items: [
        MenuItem(label: locale.show, onClick: (_) => _showMainWindow()),
        MenuItem.separator(),
        MenuItem(label: locale.create, onClick: (_) => _openCreateTask()),
        MenuItem(
          label: locale.startAll,
          onClick: (_) => unawaited(ref.read(gopeedServiceProvider).continueAllTasks(null)),
        ),
        MenuItem(
          label: locale.pauseAll,
          onClick: (_) => unawaited(ref.read(gopeedServiceProvider).pauseAllTasks(null)),
        ),
        MenuItem(label: locale.openFolder, onClick: (_) => _openDownloadFolder()),
        MenuItem(label: locale.setting, onClick: (_) => _go('/settings')),
        MenuItem.separator(),
        MenuItem(
          label: locale.donate,
          onClick: (_) => unawaited(launchUrl(Uri.parse('https://gopeed.com/docs/donate'))),
        ),
        MenuItem(label: version),
        MenuItem.separator(),
        MenuItem(label: locale.exit, onClick: (_) => _exit()),
      ],
    );

    if (!Util.isLinux()) {
      await trayManager.setToolTip('Gopeed');
    }
    await trayManager.setContextMenu(menu);
    trayManager.removeListener(this);
    trayManager.addListener(this);
    _trayLocaleConfig = localeConfig;
  }

  Future<void> _initHostRpc() async {
    final captureSession = ref.read(downloadProgressWindowControllerProvider.notifier).captureSession;
    await HostRpcService.instance.start(
      onCreate: (createTask, silent, panel) async {
        final pendingUpdate = ref.read(pendingUpdateTaskProvider);
        if (pendingUpdate != null && createTask.req != null) {
          ref
              .read(pendingUpdateRequestProvider.notifier)
              .set(PendingUpdateRequest(task: pendingUpdate, createTask: createTask));
          await _showMainWindow();
          return false;
        }
        final request = createTask.req;
        if (request != null) {
          request.labels = {...?request.labels, Request.browserCaptureLabel: captureSession};
        }
        if (silent) {
          await ref.read(gopeedServiceProvider).createTask(createTask);
          return false;
        }
        await AppRouter.openCreateTask(createTask: createTask, panel: panel);
        return true;
      },
      onForward: ({required path, required method, data, query}) {
        return api.forward(path, method: method, data: data, queryParameters: query);
      },
    );
  }

  Future<void> _initDesktopIntegrations() async {
    try {
      registerUrlScheme('gopeed');
      final runtime = ref.read(appRuntimeControllerProvider).value;
      if (runtime?.downloaderConfig.extra.defaultBtClient == true) {
        registerDefaultTorrentClient();
      }
    } catch (error, stackTrace) {
      logger.w('register scheme failed', error, stackTrace);
    }

    try {
      await installHost();
      for (final browser in Browser.values) {
        await installManifest(browser);
      }
    } catch (error, stackTrace) {
      logger.w('browser extension host integration failed', error, stackTrace);
    }

    try {
      await installUpdater();
    } catch (error, stackTrace) {
      // Native helper assets are generated by release builds, so their absence
      // in a source/debug bundle must not prevent the app from starting.
      logger.w('updater integration failed', error, stackTrace);
    }
  }

  Future<void> _initLaunchAtStartup() async {
    if (!Util.isWindows() && !Util.isLinux()) {
      return;
    }
    launchAtStartup.setup(appName: packageInfo.appName, appPath: Platform.resolvedExecutable, args: const ['--hidden']);
    _launchAtStartup = await launchAtStartup.isEnabled();
  }

  Future<void> setLaunchAtStartup(bool enabled) async {
    if (!Util.isWindows() && !Util.isLinux()) {
      return;
    }
    if (enabled) {
      await launchAtStartup.enable();
    } else {
      await launchAtStartup.disable();
    }
    _launchAtStartup = enabled;
    _emit();
  }

  Future<void> _initCheckUpdate() async {
    final runtime = ref.read(appRuntimeControllerProvider).value;
    if (runtime?.downloaderConfig.extra.notifyWhenNewVersion == false) return;
    await checkForUpdate();
  }

  Future<VersionInfo?> checkForUpdate() {
    return _checkUpdateFuture ??= _performUpdateCheck().whenComplete(() => _checkUpdateFuture = null);
  }

  Future<VersionInfo?> _performUpdateCheck() async {
    _updateStatus = AppUpdateStatus.checking;
    _updateError = null;
    _emit();
    try {
      _latestVersion = await checkUpdate();
      _updateStatus = _latestVersion == null ? AppUpdateStatus.upToDate : AppUpdateStatus.available;
      _emit();
      return _latestVersion;
    } catch (error, stackTrace) {
      _latestVersion = null;
      _updateStatus = AppUpdateStatus.failed;
      _updateError = error.toString();
      _emit();
      logger.w('check update failed', error, stackTrace);
      return null;
    }
  }

  Future<void> startUpdate(VersionInfo versionInfo, UpdateProgressCallback onProgress) async {
    await updateApp(versionInfo, service: ref.read(gopeedServiceProvider), onProgress: onProgress);
  }

  AppPlatformState _snapshot() => AppPlatformState(
    started: _started,
    launchAtStartup: _launchAtStartup,
    updateStatus: _updateStatus,
    latestVersion: _latestVersion,
    updateError: _updateError,
  );

  void _emit() {
    state = AsyncValue.data(_snapshot());
  }

  String _safeVersionLabel(String label) {
    try {
      return '$label（$appVersion）';
    } catch (_) {
      return label;
    }
  }

  Future<void> _showMainWindow() async {
    await windowManager.show();
    // Focusing also restores a minimized window.
    await windowManager.focus();
  }

  Future<void> _openDownloadFolder() async {
    final path = ref.read(appRuntimeControllerProvider).value?.downloaderConfig.downloadDir ?? '';
    try {
      if (path.isNotEmpty && await Directory(path).exists() && await FileExplorer.open(path)) return;
    } on FileSystemException catch (error, stackTrace) {
      logger.w('Cannot access download directory', error, stackTrace);
    }
    if (!ref.mounted) return;
    await _showMainWindow();
    final context = AppRouter.rootNavigatorKey.currentContext;
    if (context != null && context.mounted) {
      final locale = context.l10n;
      showAppToast(
        context,
        path.isEmpty ? locale.downloadDirValid : locale.unableOpenPath(path),
        type: AppToastType.error,
      );
    }
  }

  Future<void> _openCreateTask() async {
    await _showMainWindow();
    await AppRouter.openCreateTask();
  }

  Future<void> _go(String route) async {
    final context = AppRouter.rootNavigatorKey.currentContext;
    await _showMainWindow();
    if (context != null && context.mounted) {
      context.go(route);
    }
  }

  Future<void> _exit() async {
    try {
      await HostRpcService.instance.stop();
      await AppWindowCapabilityHost.instance.stop();
      await LibgopeedBoot.instance.stop();
    } catch (_) {}
    await windowManager.destroy();
  }

  @override
  void onWindowClose() async {
    final isPreventClose = await windowManager.isPreventClose();
    if (isPreventClose) {
      await windowManager.hide();
    }
  }

  @override
  void onWindowFocus() {
    // Showing the window brings its taskbar or Dock entry back.
    if (_hideTaskbarEntry) {
      unawaited(windowManager.setSkipTaskbar(true));
    }
  }

  @override
  void onWindowMinimize() {
    // Without a taskbar entry, a minimized window would be left on the desktop.
    if (_hideTaskbarEntry && Util.isWindows()) {
      unawaited(windowManager.hide());
    }
  }

  @override
  void onTrayIconMouseDown() {
    unawaited(_showMainWindow());
  }

  @override
  void onTrayIconRightMouseDown() {
    // Windows requires a foreground menu owner to dismiss on outside clicks.
    // ignore: deprecated_member_use
    trayManager.popUpContextMenu(bringAppToFront: true);
  }

  @override
  void onWindowRestore() {
    final windowState = _windowStateAwaitingRestore;
    if (windowState == null) return;
    _windowStateAwaitingRestore = null;
    unawaited(AppWindowBootstrap.restoreMainWindowState(windowState, hidden: false));
  }

  @override
  void onWindowMaximize() {
    unawaited(
      ref.read(appRuntimeControllerProvider.notifier).updateExtraConfig((extra) {
        extra.windowState.isMaximized = true;
      }),
    );
  }

  @override
  void onWindowUnmaximize() {
    unawaited(
      ref.read(appRuntimeControllerProvider.notifier).updateExtraConfig((extra) {
        extra.windowState.isMaximized = false;
      }),
    );
  }

  @override
  void onWindowResize() {
    _windowsResizeSave();
  }
}
