import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/api/model/downloader_config.dart';
import 'package:gopeed/app/application/app_runtime_controller.dart';
import 'package:gopeed/core/capabilities/app_capabilities.dart';
import 'package:gopeed/core/capabilities/capability_rpc.dart';
import 'package:gopeed/core/capabilities/gopeed_capability.dart';
import 'package:gopeed/core/common/start_config.dart';
import 'package:gopeed/core/common/api_server_state.dart';
import 'package:gopeed/features/settings/application/settings_controller.dart';

import '../../../config_patch_backend.dart';

void main() {
  test('settings reload backend config after the page releases its provider', () async {
    var backendDirectory = 'D:/Initial';
    var getConfigCalls = 0;
    final registry = CapabilityRegistry(createAppCapabilityCodecs())
      ..bind(GopeedMethods.getConfig, (_) {
        getConfigCalls++;
        return DownloaderConfig(downloadDir: backendDirectory);
      });
    final container = ProviderContainer(
      overrides: [
        appCapabilitiesProvider.overrideWithValue(AppCapabilities(LocalCapabilityInvoker(registry))),
        appRuntimeControllerProvider.overrideWith(_TestRuntimeController.new),
      ],
    );
    addTearDown(container.dispose);

    final firstListener = container.listen(settingsControllerProvider, (_, _) {}, fireImmediately: true);
    expect((await container.read(settingsControllerProvider.future)).config.downloadDir, 'D:/Initial');
    firstListener.close();
    await container.pump();

    backendDirectory = 'E:/Created task';
    final secondListener = container.listen(settingsControllerProvider, (_, _) {}, fireImmediately: true);
    addTearDown(secondListener.close);
    expect((await container.read(settingsControllerProvider.future)).config.downloadDir, 'E:/Created task');
    expect(getConfigCalls, 2);
  });

  test('settings save preserves backend-owned client preferences', () async {
    final backend = DownloaderConfig()
      ..extra.windowState = WindowStateConfig(isMaximized: true, width: 1200, height: 800)
      ..extra.createHistory = ['https://example.com/existing.zip']
      ..extra.deviceId = 'existing-client';
    DownloaderConfig? saved;
    final registry = CapabilityRegistry(createAppCapabilityCodecs())
      ..bind(GopeedMethods.getConfig, (_) => DownloaderConfig.fromJson(backend.toJson()))
      ..bind(GopeedMethods.patchConfig, (patch) {
        final config = applyConfigPatch(backend, patch);
        saved = DownloaderConfig.fromJson(config.toJson());
        return const RpcUnit();
      });
    final container = ProviderContainer(
      overrides: [
        appCapabilitiesProvider.overrideWithValue(AppCapabilities(LocalCapabilityInvoker(registry))),
        appRuntimeControllerProvider.overrideWith(_TestRuntimeController.new),
      ],
    );
    addTearDown(container.dispose);

    final controller = container.read(settingsControllerProvider.notifier);
    await container.read(settingsControllerProvider.future);
    await controller.save(DownloaderConfig(downloadDir: 'E:/New'));

    expect(saved?.downloadDir, 'E:/New');
    expect(saved?.extra.windowState.isMaximized, isTrue);
    expect(saved?.extra.createHistory, ['https://example.com/existing.zip']);
    expect(saved?.extra.deviceId, 'existing-client');
  });

  test('settings save keeps the API config saved after the page was loaded', () async {
    var backend = DownloaderConfig();
    final registry = CapabilityRegistry(createAppCapabilityCodecs())
      ..bind(GopeedMethods.getConfig, (_) => DownloaderConfig.fromJson(backend.toJson()))
      ..bind(GopeedMethods.patchConfig, (patch) {
        final config = applyConfigPatch(backend, patch);
        backend = DownloaderConfig.fromJson(config.toJson());
        return const RpcUnit();
      });
    final container = _settingsContainer(registry);
    addTearDown(container.dispose);
    final loaded = await container.read(settingsControllerProvider.future);
    final draft = DownloaderConfig.fromJson(loaded.config.toJson());

    // Starting the API server writes its config without going through the page.
    backend.api
      ..enable = true
      ..mcpEnable = true
      ..address = '127.0.0.1:4321'
      ..token = 'secret';
    backend.downloadDir = '/from-create-window';
    backend.maxRunning = 17;
    draft.githubMirror.enabled = !draft.githubMirror.enabled;
    await container.read(settingsControllerProvider.notifier).save(draft);

    expect(backend.downloadDir, '/from-create-window');
    expect(backend.maxRunning, 17);
    expect(backend.githubMirror.enabled, draft.githubMirror.enabled);
    expect(backend.api.enable, isTrue);
    expect(backend.api.mcpEnable, isTrue);
    expect(backend.api.address, '127.0.0.1:4321');
    expect(backend.api.token, 'secret');
    final state = container.read(settingsControllerProvider).requireValue;
    expect(state.config.api.token, 'secret');
  });

  test('stale editor sends only changed fields across interleaved window writes', () async {
    var backend = DownloaderConfig(downloadDir: '/old')
      ..proxy.pwd = 'password'
      ..protocolConfig.bt.customTrackers = ['udp://old.example:80/announce'];
    final patches = <Map<String, dynamic>>[];
    final registry = CapabilityRegistry(createAppCapabilityCodecs())
      ..bind(GopeedMethods.getConfig, (_) => DownloaderConfig.fromJson(backend.toJson()))
      ..bind(GopeedMethods.patchConfig, (patch) {
        // The other window writes after the editor's GET but before its PATCH.
        backend
          ..downloadDir = '/window-${patches.length}'
          ..extra.windowState = WindowStateConfig(width: 1234, height: 800)
          ..api.token = 'new'
          ..proxy.usr = 'other';
        patches.add(patch);
        backend = applyConfigPatch(backend, patch);
        return const RpcUnit();
      });
    final container = _settingsContainer(registry);
    addTearDown(container.dispose);
    final draft = (await container.read(settingsControllerProvider.future)).config;
    final controller = container.read(settingsControllerProvider.notifier);
    draft.proxy.pwd = '';
    await controller.save(draft);
    draft.protocolConfig.bt.customTrackers.clear();
    await controller.save(draft);
    await controller.save(draft);

    expect(patches, [
      {
        'proxy': {'pwd': ''},
      },
      {
        'protocolConfig': {
          'bt': {'customTrackers': []},
        },
      },
    ]);
    expect(backend.downloadDir, '/window-1');
    expect(backend.extra.windowState.width, 1234);
    expect(backend.api.token, 'new');
    expect(backend.proxy.usr, 'other');
    expect(backend.proxy.pwd, isEmpty);
    expect(backend.protocolConfig.bt.customTrackers, isEmpty);
  });

  test('a background reload cannot rebase a pending edit onto another window’s directory', () async {
    var backend = DownloaderConfig(downloadDir: '/old');
    final refreshStarted = Completer<void>();
    final releaseRefresh = Completer<void>();
    final saveStarted = Completer<void>();
    final releaseSave = Completer<void>();
    var reads = 0;
    final patches = <Map<String, dynamic>>[];
    final registry = CapabilityRegistry(createAppCapabilityCodecs())
      ..bind(GopeedMethods.getConfig, (_) async {
        final read = ++reads;
        if (read == 2) {
          refreshStarted.complete();
          await releaseRefresh.future;
        } else if (read == 3) {
          saveStarted.complete();
          await releaseSave.future;
        }
        return DownloaderConfig.fromJson(backend.toJson());
      })
      ..bind(GopeedMethods.patchConfig, (patch) {
        patches.add(patch);
        backend = applyConfigPatch(backend, patch);
        return const RpcUnit();
      });
    final container = _settingsContainer(registry);
    addTearDown(container.dispose);
    final draft = (await container.read(settingsControllerProvider.future)).config;
    final controller = container.read(settingsControllerProvider.notifier);
    backend.downloadDir = '/other-window';
    final refresh = controller.reload(showLoading: false);
    await refreshStarted.future;
    final save = controller.save(draft..maxRunning = 12);
    await saveStarted.future;
    releaseRefresh.complete();
    await refresh;
    releaseSave.complete();
    await save;

    expect(patches, [
      {'maxRunning': 12},
    ]);
    expect(backend.downloadDir, '/other-window');
  });

  test('protocol edits use a single PATCH and reload backend-owned tracker results', () async {
    final backend = DownloaderConfig();
    final puts = <DownloaderConfig>[];
    final registry = CapabilityRegistry(createAppCapabilityCodecs())
      ..bind(GopeedMethods.getConfig, (_) => DownloaderConfig.fromJson(backend.toJson()))
      ..bind(GopeedMethods.patchConfig, (patch) {
        final config = applyConfigPatch(backend, patch);
        puts.add(config);
        // Simulate the backend retaining its read-only results on PATCH.
        backend.protocolConfig.bt.listenPort = config.protocolConfig.bt.listenPort;
        return const RpcUnit();
      });
    final container = _settingsContainer(registry);
    addTearDown(container.dispose);
    final initial = await container.read(settingsControllerProvider.future);
    final draft = DownloaderConfig.fromJson(initial.config.toJson())..protocolConfig.bt.listenPort = 6881;
    backend.protocolConfig.bt.state.trackerSources = {
      'https://example.com/list': ['udp://fresh.example:80/announce'],
    };
    backend.protocolConfig.bt.state.lastTrackerUpdateTime = DateTime.utc(2026, 10, 19);
    await container.read(settingsControllerProvider.notifier).save(draft);
    expect(puts, hasLength(1));
    expect(puts.single.protocolConfig.bt.listenPort, 6881);
    final saved = container.read(settingsControllerProvider).requireValue;
    expect(saved.config.protocolConfig.bt.state.trackerSources['https://example.com/list'], [
      'udp://fresh.example:80/announce',
    ]);
    expect(saved.saving, isFalse);
  });

  for (final field in ['port', 'DHT', 'PEX']) {
    test('$field restart notice follows successful persisted changes only', () async {
      var backend = DownloaderConfig();
      var failNextSave = false;
      final registry = CapabilityRegistry(createAppCapabilityCodecs())
        ..bind(GopeedMethods.getConfig, (_) => DownloaderConfig.fromJson(backend.toJson()))
        ..bind(GopeedMethods.patchConfig, (patch) {
          final config = applyConfigPatch(backend, patch);
          if (failNextSave) {
            failNextSave = false;
            throw StateError('offline');
          }
          backend = DownloaderConfig.fromJson(config.toJson());
          return const RpcUnit();
        });
      final container = _settingsContainer(registry);
      addTearDown(container.dispose);
      final initial = await container.read(settingsControllerProvider.future);
      final controller = container.read(settingsControllerProvider.notifier);
      final draft = DownloaderConfig.fromJson(initial.config.toJson());
      switch (field) {
        case 'port':
          draft.protocolConfig.bt.listenPort = 6881;
        case 'DHT':
          draft.protocolConfig.bt.disableDht = true;
        case 'PEX':
          draft.protocolConfig.bt.disablePex = true;
      }
      failNextSave = true;
      await expectLater(controller.save(draft), throwsStateError);
      expect((await controller.save(draft)).btRestartRequired, isTrue);
      expect((await controller.save(draft)).btRestartRequired, isFalse);
      draft.protocolConfig.bt.seedRatio = 2;
      expect((await controller.save(draft)).btRestartRequired, isFalse);
      expect((await controller.save(initial.config)).btRestartRequired, isTrue);
    });
  }

  test('rapid config saves run in order and keep the latest user edits', () async {
    final backend = DownloaderConfig();
    final entered = Completer<void>();
    final release = Completer<void>();
    final puts = <DownloaderConfig>[];
    final registry = CapabilityRegistry(createAppCapabilityCodecs())
      ..bind(GopeedMethods.getConfig, (_) => DownloaderConfig.fromJson(backend.toJson()))
      ..bind(GopeedMethods.patchConfig, (patch) async {
        final config = applyConfigPatch(backend, patch);
        if (puts.isNotEmpty) {
          expect(patch, {
            'protocolConfig': {
              'bt': {
                'customTrackers': ['udp://custom.example:80/announce'],
              },
            },
          });
        }
        puts.add(DownloaderConfig.fromJson(config.toJson()));
        if (puts.length == 1) {
          entered.complete();
          await release.future;
        }
        backend.protocolConfig = config.protocolConfig;
        return const RpcUnit();
      });
    final container = _settingsContainer(registry);
    addTearDown(container.dispose);
    final initial = await container.read(settingsControllerProvider.future);
    final controller = container.read(settingsControllerProvider.notifier);
    final first = DownloaderConfig.fromJson(initial.config.toJson())..protocolConfig.bt.listenPort = 6881;
    final savingFirst = controller.save(first);
    await entered.future;
    final second = DownloaderConfig.fromJson(first.toJson())
      ..protocolConfig.bt.customTrackers = ['udp://custom.example:80/announce'];
    final savingSecond = controller.save(second);
    expect(puts.length, 1);
    release.complete();
    final results = await Future.wait([savingFirst, savingSecond]);
    expect(results.map((result) => result.btRestartRequired), [true, false]);
    expect(puts, hasLength(2));
    expect(puts[0].protocolConfig.bt.listenPort, 6881);
    expect(puts[1].protocolConfig.bt.listenPort, 6881);
    expect(puts[1].protocolConfig.bt.customTrackers, ['udp://custom.example:80/announce']);
    expect(container.read(settingsControllerProvider).requireValue.config.protocolConfig.bt.customTrackers, [
      'udp://custom.example:80/announce',
    ]);
  });

  test('a failed save clears saving state and the same change can be retried', () async {
    final backend = DownloaderConfig();
    var attempts = 0;
    final registry = CapabilityRegistry(createAppCapabilityCodecs())
      ..bind(GopeedMethods.getConfig, (_) => DownloaderConfig.fromJson(backend.toJson()))
      ..bind(GopeedMethods.patchConfig, (patch) {
        final config = applyConfigPatch(backend, patch);
        if (++attempts == 1) throw StateError('offline');
        backend.protocolConfig = config.protocolConfig;
        return const RpcUnit();
      });
    final container = _settingsContainer(registry);
    addTearDown(container.dispose);
    final initial = await container.read(settingsControllerProvider.future);
    final controller = container.read(settingsControllerProvider.notifier);
    final draft = DownloaderConfig.fromJson(initial.config.toJson())..protocolConfig.bt.listenPort = 6881;
    await expectLater(controller.save(draft), throwsStateError);
    expect(container.read(settingsControllerProvider).requireValue.saving, isFalse);
    await controller.save(draft);
    expect(attempts, 2);
    expect(backend.protocolConfig.bt.listenPort, 6881);
  });
}

ProviderContainer _settingsContainer(CapabilityRegistry registry) {
  final container = ProviderContainer(
    overrides: [
      appCapabilitiesProvider.overrideWithValue(AppCapabilities(LocalCapabilityInvoker(registry))),
      appRuntimeControllerProvider.overrideWith(_TestRuntimeController.new),
    ],
  );
  container.listen(settingsControllerProvider, (_, _) {});
  return container;
}

class _TestRuntimeController extends AppRuntimeController {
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
    downloaderConfig: DownloaderConfig(downloadDir: 'C:/Stale runtime snapshot'),
  );
}
