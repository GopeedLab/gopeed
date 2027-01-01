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
import '../../api/model/create_task.dart';
import '../../api/model/create_task_batch.dart';
import '../../api/model/downloader_config.dart';
import '../../core/libgopeed_boot.dart';
import '../../core/capabilities/app_capabilities.dart';
import '../../core/entry/app_startup_options.dart';
import '../../core/utils/file_explorer.dart';
import '../../core/window/app_window_bootstrap.dart';
import '../../core/window/app_window_payload.dart';
import '../../core/window/window_capability_transport.dart';
import '../../features/tasks/application/download_progress_submission.dart';
import '../../features/tasks/application/download_progress_window_controller.dart';
import '../../features/tasks/application/pending_update_task.dart';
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
  bool _trayInitialized = false;
  String? _trayLocaleConfig;
  bool _hideMenuBarIcon = false;
  WindowStateConfig? _windowStateAwaitingRestore;
  bool _updateInitialized = false;
  bool _launchAtStartup = false;
  bool _hideTaskbarEntry = false;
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
    final extra = runtime.downloaderConfig.extra;
    await _updateTaskbarEntry(extra);
    final hideMenuBarIconChanged =
        _hideMenuBarIcon != extra.hideMenuBarIcon;
    if (_trayLocaleConfig != extra.locale || hideMenuBarIconChanged) {
      await _updateTrayVisibility(extra);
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
    await _updateTrayVisibility(extra);
    await _initHostRpc();
    unawaited(_initDesktopIntegrations());
    await _initLaunchAtStartup();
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
    
    // Validate: prevent startup-to-tray mode + hidden menu bar icon combination
    // which would leave the user unable to reopen Gopeed.
    if (_hideTaskbarEntry && extra.hideMenuBarIcon) {
      final context = AppRouter.rootNavigatorKey.currentContext;
      if (context != null && context.mounted) {
        final locale = context.l10n;
        showAppToast(
          context,
          locale.startupWindowMenuBarHiddenWarning,
          type: AppToastType.warning,
        );
      }
      // Force window to be visible instead
      await windowManager.setSkipTaskbar(false);
      _hideTaskbarEntry = false;
    }
    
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
        AppWindowBootstrap.maximizeOnFirstShow(extra.windowState);
    }
  }

  /// Updates tray visibility based on hideMenuBarIcon setting.
  /// Removes tray when hidden, recreates when shown.
  /// Called on startup and on config changes.
  Future<void> _updateTrayVisibility(ExtraConfig extra) async {
    final hideIcon = Util.isMacos() && extra.hideMenuBarIcon;
    
    if (hideIcon && !_hideMenuBarIcon) {
      // Tray was visible, now need to hide it
      await trayManager.destroy();
      trayManager.removeListener(this);
      _hideMenuBarIcon = true;
      _trayLocaleConfig = extra.locale;
      // Mark as initialized since we've handled this state
      _trayInitialized = true;
      // Also ensure the window is visible when hiding the menu bar icon,
      // to prevent the user from getting stuck with no way to reopen.
      if (_hideTaskbarEntry) {
        await windowManager.setSkipTaskbar(false);
        _hideTaskbarEntry = false;
      }
    } else if (!hideIcon && _hideMenuBarIcon) {
      // Tray was hidden, now need to show it
      await _initTray(extra);
      // Ensure the window is visible when showing the menu bar icon
      if (_hideTaskbarEntry) {
        await windowManager.setSkipTaskbar(false);
        _hideTaskbarEntry = false;
      }
    } else if (!_trayInitialized) {
      // First time initialization on startup
      _trayInitialized = true;
      if (hideIcon) {
        _hideMenuBarIcon = true;
        _trayLocaleConfig = extra.locale;
        // Don't create tray - it will be hidden
        // Also ensure the window is visible to prevent getting stuck
        if (_hideTaskbarEntry) {
          await windowManager.setSkipTaskbar(false);
          _hideTaskbarEntry = false;
        }
        return;
      }
      await _initTray(extra);
      // Ensure the window is visible after initial tray creation
      if (_hideTaskbarEntry) {
        await windowManager.setSkipTaskbar(false);
        _hideTaskbarEntry = false;
      }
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

  Future<void> _initTray(ExtraConfig? extra) async {
    final localeConfig = extra?.locale ?? '';
    
    // On macOS, skip tray initialization if hideMenuBarIcon is enabled
    if (Util.isMacos() && extra?.hideMenuBarIcon == true) {
      // Destroy any existing tray and remove listener to avoid duplication
      await trayManager.destroy();
      trayManager.removeListener(this);
      _hideMenuBarIcon = true;
      _trayLocaleConfig = localeConfig;
      return;
    }
    
    _hideMenuBarIcon = false;
    
    final locale = appLocalizationsFor(localeConfig);
    if (Util.isWindows()) {
      await trayManager.setIcon('assets/tray_icon/icon.ico');
    } else if (Util.isMacos()) {
      await trayManager.setIcon('assets/tray_icon/icon_mac.png', isTemplate: true);
    } else if (Util.isFlatpak() || Platform.environment.containsKey('SNAP')) {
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
        MenuItem(label: locale.exit, onClick: (_) => exitApp()),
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
    await HostRpcService.instance.start(
      onShow: (route) async {
        if (route == null) return _showMainWindow();
        if (route != '/tasks') return _go(route);
        await _showMainWindow();
        await ref.read(appCapabilitiesProvider).navigation.showDownloadingTasks();
      },
      onCreate: handleCreateRequest,
      onForward: ({required path, required method, data, query}) {
        return api.forward(path, method: method, data: data, queryParameters: query);
      },
    );
  }

  @visibleForTesting
  Future<bool> handleCreateRequest(CreateTask createTask, bool silent, BrowserPanel? panel) async {
    final pendingUpdate = ref.read(pendingUpdateTaskProvider);
    if (pendingUpdate != null && createTask.req != null) {
      ref
          .read(pendingUpdateRequestProvider.notifier)
          .set(PendingUpdateRequest(task: pendingUpdate, createTask: createTask));
      await _showMainWindow();
      return false;
    }
    if (silent) {
      final taskId = await ref.read(gopeedServiceProvider).createTask(createTask);
      await ref.read(downloadProgressWindowControllerProvider.notifier).submissionSucceeded([
        DownloadProgressSubmission(
          group: false,
          topLevelCount: 1,
          result: CreateTaskBatchResult(taskIds: [taskId]),
        ),
      ]);
      return false;
    }
    await AppRouter.openCreateTask(createTask: createTask, panel: panel, source: CreateTaskSource.browser);
    return true;
  }

  Future<void> _initDesktopIntegrations() async {
    // Flatpak exports its desktop entry. Browser hosts and the native updater
    // need to run outside the application sandbox.
    if (Util.isFlatpak()) return;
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
    if (!(Util.isWindows() || Util.isLinux()) || Util.isFlatpak()) return;
    launchAtStartup.setup(appName: packageInfo.appName, appPath: Platform.resolvedExecutable, args: const ['--hidden']);
    _launchAtStartup = await launchAtStartup.isEnabled();
  }

  Future<void> setLaunchAtStartup(bool enabled) async {
    if (Util.isFlatpak()) return;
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

  /// Stops the in-process services and destroys the window. Shared by the tray
  /// menu and the automatic shutdown after the last download task.
  ///
  /// Destroying the main window ends the process: the desktop runners quit
  /// their message loop on window close, so the child windows opened through
  /// `AppWindowLauncher` go away with it and do not need to be closed here.
  Future<void> exitApp() async {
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
