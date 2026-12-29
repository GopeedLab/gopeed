import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/api/model/create_task.dart';
import 'package:gopeed/api/model/downloader_config.dart';
import 'package:gopeed/api/model/request.dart';
import 'package:gopeed/app/application/app_platform_controller.dart';
import 'package:gopeed/app/application/app_runtime_controller.dart';
import 'package:gopeed/core/capabilities/app_capabilities.dart';
import 'package:gopeed/core/capabilities/capability_rpc.dart';
import 'package:gopeed/core/capabilities/gopeed_capability.dart';
import 'package:gopeed/core/common/api_server_state.dart';
import 'package:gopeed/core/common/start_config.dart';
import 'package:gopeed/features/tasks/application/download_progress_window_controller.dart';
import 'package:gopeed/util/updater.dart';

void main() {
  test('runtime updates do not rebuild the platform controller', () async {
    final container = ProviderContainer(
      overrides: [
        appRuntimeControllerProvider.overrideWith(_TestRuntimeController.new),
        appPlatformControllerProvider.overrideWith(_TestPlatformController.new),
      ],
    );
    addTearDown(container.dispose);
    final subscription = container.listen(appPlatformControllerProvider, (_, _) {}, fireImmediately: true);
    addTearDown(subscription.close);

    await container.read(appPlatformControllerProvider.future);
    final platformController = container.read(appPlatformControllerProvider.notifier) as _TestPlatformController;
    final runtimeController = container.read(appRuntimeControllerProvider.notifier) as _TestRuntimeController;

    expect(platformController.buildCount, 1);

    runtimeController.completeRuntime();
    await container.read(appRuntimeControllerProvider.future);
    await Future<void>.delayed(Duration.zero);
    expect(platformController.updateCheckCount, 1);

    final config = DownloaderConfig.fromJson(runtimeController.state.requireValue.downloaderConfig.toJson());
    config.extra.locale = 'zh';
    runtimeController.replaceDownloaderConfig(config);
    await container.pump();

    expect(platformController.buildCount, 1);
  });

  test('silent browser captures open the created task through the shared handler', () async {
    debugDefaultTargetPlatformOverride = TargetPlatform.windows;
    addTearDown(() => debugDefaultTargetPlatformOverride = null);
    final created = <CreateTask>[];
    final registry = CapabilityRegistry(createAppCapabilityCodecs())
      ..bind(GopeedMethods.getConfig, (_) => DownloaderConfig()..extra.showDownloadProgressWindow = true)
      ..bind(GopeedMethods.createTask, (task) {
        created.add(task);
        return 'silent-task';
      });
    final container = ProviderContainer(
      overrides: [
        appRuntimeControllerProvider.overrideWith(_TestRuntimeController.new),
        appPlatformControllerProvider.overrideWith(_TestPlatformController.new),
        appCapabilitiesProvider.overrideWithValue(AppCapabilities(LocalCapabilityInvoker(registry))),
        downloadProgressWindowControllerProvider.overrideWith(_Windows.new),
      ],
    );
    addTearDown(container.dispose);
    final windows = container.read(downloadProgressWindowControllerProvider.notifier) as _Windows;
    await container.read(appPlatformControllerProvider.future);
    final platform = container.read(appPlatformControllerProvider.notifier) as _TestPlatformController;

    final handled = await platform.handleCreateRequest(
      CreateTask(req: Request(url: 'https://example.com/silent.zip', labels: const {'source': 'browser'})),
      true,
      null,
    );

    expect(handled, isFalse);
    expect(created.single.req?.labels, {'source': 'browser'});
    expect(windows.opened, ['silent-task']);
  });
}

class _Windows extends DownloadProgressWindowController {
  final opened = <String>[];

  @override
  Future<void> openWindow(String taskId) async => opened.add(taskId);
}

class _TestPlatformController extends AppPlatformController {
  int buildCount = 0;
  int updateCheckCount = 0;

  @override
  bool get isDesktop => false;

  @override
  Future<AppPlatformState> build() {
    buildCount++;
    return super.build();
  }

  @override
  Future<VersionInfo?> checkForUpdate() async {
    updateCheckCount++;
    return null;
  }
}

class _TestRuntimeController extends AppRuntimeController {
  final _pendingRuntime = Completer<AppRuntimeState>();

  @override
  Future<AppRuntimeState> build() => _pendingRuntime.future;

  void completeRuntime() {
    _pendingRuntime.complete(
      AppRuntimeState(
        startConfig: StartConfig(),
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
      ),
    );
  }
}
