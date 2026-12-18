import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/api/model/downloader_config.dart';
import 'package:gopeed/app/application/app_platform_controller.dart';
import 'package:gopeed/app/application/app_runtime_controller.dart';
import 'package:gopeed/core/common/api_server_state.dart';
import 'package:gopeed/core/common/start_config.dart';
import 'package:gopeed/util/updater.dart';

void main() {
  test('non-desktop build does not wire the auto exit watch', () async {
    final container = ProviderContainer(
      overrides: [
        appRuntimeControllerProvider.overrideWith(_WiringRuntimeController.new),
        appPlatformControllerProvider.overrideWith(_NonDesktopPlatformController.new),
      ],
    );
    addTearDown(container.dispose);
    final subscription = container.listen(appPlatformControllerProvider, (_, _) {}, fireImmediately: true);
    addTearDown(subscription.close);

    await container.read(appPlatformControllerProvider.future);
    await container.pump();
    final controller = container.read(appPlatformControllerProvider.notifier) as _NonDesktopPlatformController;

    expect(controller.autoExitWatchActive, isFalse);
  });
}

class _NonDesktopPlatformController extends AppPlatformController {
  @override
  bool get isDesktop => false;

  @override
  Future<VersionInfo?> checkForUpdate() async => null;
}

class _WiringRuntimeController extends AppRuntimeController {
  @override
  Future<AppRuntimeState> build() async => AppRuntimeState(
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
    downloaderConfig: DownloaderConfig(autoExitWhenAllDone: true),
  );
}
