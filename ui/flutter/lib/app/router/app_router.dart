import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';
import 'package:go_router/go_router.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../features/tasks/application/task_list_navigation.dart';

import '../../features/extensions/presentation/pages/extensions_page.dart';
import '../../features/extensions/presentation/pages/extension_details_page.dart';
import '../../features/extensions/application/extensions_controller.dart';
import '../../features/auth/application/web_auth_controller.dart';
import '../../features/auth/presentation/pages/login_page.dart';
import '../../features/home/presentation/pages/home_page.dart';
import '../../features/settings/presentation/pages/settings_page.dart';
import '../../api/model/create_task.dart';
import '../../core/window/app_window_chrome.dart';
import '../../core/window/app_window_launcher.dart';
import '../../core/window/app_window_payload.dart';
import '../../features/tasks/application/pending_create_task.dart';
import 'app_window_content.dart';
import 'app_window_page.dart';
import '../../features/tasks/domain/task_record.dart';
import '../../features/tasks/presentation/pages/task_details_page.dart';
import '../../features/tasks/presentation/pages/task_files_page.dart';
import 'shells/main_shell.dart';
import 'mobile_exit_guard.dart';
import 'runtime_page.dart';

class AppRouter {
  static final GlobalKey<NavigatorState> rootNavigatorKey = GlobalKey<NavigatorState>();

  static bool get _isMobile =>
      !kIsWeb && (defaultTargetPlatform == TargetPlatform.android || defaultTargetPlatform == TargetPlatform.iOS);

  static Future<bool> openDownloadProgress(String taskId) =>
      AppWindowLauncher.open(AppWindowPayload.downloadProgress(taskId));

  /// Opens the task form as a desktop child window, Web modal, or mobile page.
  static Future<void> openCreateTask({CreateTask? createTask}) async {
    const location = '/create';
    final payload = AppWindowPayload.createTask(createTask: createTask?.toJson());
    if (AppWindowChrome.isDesktopWindow && await AppWindowLauncher.open(payload)) return;
    final context = rootNavigatorKey.currentContext;
    if (context == null || !context.mounted) return;
    final router = GoRouter.of(context);
    if (router.state.uri.path == location) {
      // Native share intents may arrive while the creation page is already open.
      if (payload.createTask case final data?) {
        ProviderScope.containerOf(
          context,
          listen: false,
        ).read(pendingCreateTaskProvider.notifier).set(CreateTask.fromJson(data));
      }
      return;
    }
    if (_isMobile) {
      router.go(location, extra: payload.toRaw());
    } else {
      unawaited(router.push<void>(location, extra: payload.toRaw()));
    }
  }

  static void showDownloadingTasks() {
    final context = rootNavigatorKey.currentContext;
    if (context == null || !context.mounted) return;
    ProviderScope.containerOf(context, listen: false).read(taskListNavigationProvider.notifier).showDownloading();
    GoRouter.of(context).go('/');
  }

  static GoRouter build(WebAuthController webAuthController) {
    // Keep desktop and web sections as peers; native mobile retains home below them.
    final isMobile = _isMobile;
    final sectionRoutes = [
      GoRoute(
        path: isMobile ? 'extensions' : '/extensions',
        builder: _runtimePage((context, state) => const ExtensionsPage()),
        routes: [
          GoRoute(
            path: ':id',
            builder: _runtimePage(
              (context, state) => ExtensionDetailsPage(
                extensionId: state.pathParameters['id'] ?? '',
                initialItem: state.extra is ExtensionListItem ? state.extra as ExtensionListItem : null,
              ),
            ),
          ),
        ],
      ),
      GoRoute(
        path: isMobile ? 'settings' : '/settings',
        builder: _runtimePage((context, state) => const SettingsPage()),
        routes: [
          GoRoute(
            path: ':section',
            builder: _runtimePage((context, state) => SettingsPage(sectionKey: state.pathParameters['section'])),
          ),
        ],
      ),
    ];
    return GoRouter(
      navigatorKey: rootNavigatorKey,
      refreshListenable: webAuthController,
      redirect: (context, state) {
        final location = resolveWebLocation(state.uri);
        final onLoginPage = location.path == '/login';
        if (webAuthController.loginRequired) {
          if (onLoginPage) return null;
          return Uri(path: '/login', queryParameters: {'from': location.toString()}).toString();
        }
        if (onLoginPage) {
          final from = Uri.parse(_safeReturnLocation(location.queryParameters['from']));
          return resolveWebLocation(from).toString();
        }
        if (location.toString() == state.uri.toString()) return null;
        return location.toString();
      },
      routes: [
        GoRoute(path: '/login', parentNavigatorKey: rootNavigatorKey, builder: (context, state) => const LoginPage()),
        ShellRoute(
          builder: (context, state, child) => MobileExitGuard(child: MainShell(child: child)),
          routes: [
            GoRoute(
              path: '/',
              builder: _runtimePage((context, state) => const HomePage()),
              routes: [
                GoRoute(
                  path: 'create',
                  parentNavigatorKey: rootNavigatorKey,
                  pageBuilder: (context, state) {
                    final payload = state.extra is String
                        ? AppWindowPayload.fromRaw(state.extra! as String)
                        : AppWindowPayload.createTask();
                    final child = RuntimePage(
                      builder: (context) => AppWindowContent.build(
                        payload,
                        modal: !isMobile,
                        onClose: (created) {
                          if (created) {
                            showDownloadingTasks();
                          } else if (context.canPop()) {
                            context.pop();
                          } else {
                            context.go('/');
                          }
                        },
                      ),
                    );
                    return isMobile
                        ? NoTransitionPage<void>(key: state.pageKey, child: child)
                        : AppWindowPage<void>(key: state.pageKey, child: child);
                  },
                ),
                GoRoute(
                  path: 'tasks/:id',
                  builder: _runtimePage(
                    (context, state) => TaskDetailsPage(
                      taskId: state.pathParameters['id'] ?? '',
                      initialTask: state.extra is TaskRecord ? state.extra as TaskRecord : null,
                    ),
                  ),
                  routes: [
                    GoRoute(
                      path: 'files',
                      builder: _runtimePage(
                        (context, state) => TaskFilesPage(
                          taskId: state.pathParameters['id'] ?? '',
                          initialTask: state.extra is TaskRecord ? state.extra as TaskRecord : null,
                        ),
                      ),
                    ),
                  ],
                ),
                if (isMobile) ...sectionRoutes,
              ],
            ),
            if (!isMobile) ...sectionRoutes,
          ],
        ),
      ],
    );
  }

  static GoRouterWidgetBuilder _runtimePage(GoRouterWidgetBuilder builder) {
    return (context, state) => RuntimePage(builder: (context) => builder(context, state));
  }

  /// Resolves a browser location into a location the router can match.
  ///
  /// The 1.x web UI was built on GetX and used paths like `/home`,
  /// `/home/task?id=...`, `/home/setting`; they are mapped onto the current
  /// routes so bookmarks, browser history and PWAs created before the upgrade
  /// keep working. Anything else that does not match a route falls back to the
  /// home page instead of the "Page Not Found" screen.
  static Uri resolveWebLocation(Uri uri) {
    final legacy = _legacyWebLocation(uri);
    if (legacy != null) return legacy;
    final normalized = _trimTrailingSlash(uri);
    return isWebLocation(normalized) ? normalized : Uri(path: '/');
  }

  static bool isWebLocation(Uri uri) {
    final segments = uri.pathSegments;
    if (segments.isEmpty) return true;
    final root = segments.first;
    final depth = segments.length;
    if (root == 'login' || root == 'create') return depth == 1;
    if (root == 'settings' || root == 'extensions') return depth <= 2;
    if (root == 'tasks') return depth == 2 || (depth == 3 && segments[2] == 'files');
    return false;
  }

  static Uri? _legacyWebLocation(Uri uri) {
    final segments = uri.pathSegments;
    if (segments.isEmpty) return null;
    if (segments.length == 1 && segments.first == 'redirect') return Uri(path: '/');
    if (segments.first != 'home') return null;
    final rest = segments.skip(1).toList();
    if (rest.isEmpty) return Uri(path: '/');
    switch (rest.first) {
      case 'task':
        // 1.x kept the id in the query string (`/home/task?id=...`), accept the
        // path form as well.
        var taskId = uri.queryParameters['id'] ?? '';
        var files = false;
        for (final segment in rest.skip(1)) {
          if (segment == 'files') {
            files = true;
          } else if (taskId.isEmpty) {
            taskId = segment;
          }
        }
        if (taskId.isEmpty) return Uri(path: '/');
        return Uri(path: files ? '/tasks/$taskId/files' : '/tasks/$taskId');
      case 'extension':
        return Uri(path: '/extensions');
      case 'setting':
        final section = uri.queryParameters['section'] ?? '';
        if (section.isNotEmpty) return Uri(path: '/settings/$section');
        return Uri(path: '/settings');
    }
    return Uri(path: '/');
  }

  static Uri _trimTrailingSlash(Uri uri) {
    if (uri.path.length > 1 && uri.path.endsWith('/')) {
      return uri.replace(path: uri.path.substring(0, uri.path.length - 1));
    }
    return uri;
  }

  static String _safeReturnLocation(String? location) {
    if (location == null || location.isEmpty) return '/';
    final uri = Uri.tryParse(location);
    if (uri == null || uri.hasScheme || uri.host.isNotEmpty || !location.startsWith('/') || uri.path == '/login') {
      return '/';
    }
    return location;
  }
}
