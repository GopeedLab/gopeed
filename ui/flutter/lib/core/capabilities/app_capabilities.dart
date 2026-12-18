import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../api/api.dart' as api;
import '../../api/config_patch.dart';
import '../../api/model/create_task.dart';
import '../../api/model/create_task_batch.dart';
import '../../api/model/downloader_config.dart';
import '../../api/model/extension.dart';
import '../../api/model/install_extension.dart';
import '../../api/model/resolve_result.dart';
import '../../api/model/resolve_task.dart';
import '../../api/model/patch_task.dart';
import '../../api/model/switch_extension.dart';
import '../../api/model/task.dart';
import '../../api/model/update_check_extension_resp.dart';
import '../../api/model/update_extension_settings.dart';
import '../window/app_window_appearance.dart';
import 'capability_rpc.dart';
import 'gopeed_capability.dart';
import 'storage_capability.dart';
import 'app_navigation_capability.dart';
import '../../app/router/app_router.dart';
import '../../app/rpc/host_rpc_service.dart';

class AppCapabilities {
  AppCapabilities(CapabilityInvoker invoker)
    : gopeed = GopeedService(invoker),
      storage = AppStorageService(invoker),
      navigation = AppNavigationService(invoker);

  final GopeedService gopeed;
  final AppStorageService storage;
  final AppNavigationService navigation;
}

class LocalAppCapabilities {
  LocalAppCapabilities._() : codecs = createAppCapabilityCodecs() {
    registry = CapabilityRegistry(codecs);
    final config = _ConfigStore();
    _bindGopeed(registry, config);
    _bindStorage(registry, config);
    registry.bind(
      NavigationMethods.panelEvent,
      (p) => HostRpcService.instance.sendPanelEvent(p['requestId'] as String, p['event'] as String, data: p['data']),
    );
    registry.bind(NavigationMethods.showDownloadingTasks, (_) {
      AppRouter.showDownloadingTasks();
      return const RpcUnit();
    });
    registry.bind(NavigationMethods.openDownloadProgress, AppRouter.openDownloadProgress);
    capabilities = AppCapabilities(LocalCapabilityInvoker(registry));
  }

  static final instance = LocalAppCapabilities._();

  final RpcCodecRegistry codecs;
  late CapabilityRegistry registry;
  late AppCapabilities capabilities;
}

final appCapabilitiesProvider = Provider<AppCapabilities>((ref) => LocalAppCapabilities.instance.capabilities);
final gopeedServiceProvider = Provider<GopeedService>((ref) => ref.watch(appCapabilitiesProvider).gopeed);
final appStorageServiceProvider = Provider<AppStorageService>((ref) => ref.watch(appCapabilitiesProvider).storage);

RpcCodecRegistry createAppCapabilityCodecs() {
  final codecs = RpcCodecRegistry();
  codecs
    ..register<AppWindowAppearance>((json) => AppWindowAppearance.fromJson(json! as Map<String, dynamic>))
    ..register<ResolveTask>((json) => ResolveTask.fromJson(json! as Map<String, dynamic>))
    ..register<ResolveResult>((json) => ResolveResult.fromJson(json! as Map<String, dynamic>))
    ..register<CreateTask>((json) => CreateTask.fromJson(json! as Map<String, dynamic>))
    ..register<CreateTaskBatch>((json) => CreateTaskBatch.fromJson(json! as Map<String, dynamic>))
    ..register<CreateTaskBatchResult>((json) => CreateTaskBatchResult.fromJson(json! as Map<String, dynamic>))
    ..register<DownloaderConfig>((json) => DownloaderConfig.fromJson(json! as Map<String, dynamic>))
    ..register<TaskRuntimeStatus>((json) => TaskRuntimeStatus.fromJson(json! as Map<String, dynamic>))
    ..register<List<Task>>(
      (json) =>
          (json! as List<dynamic>).map((item) => Task.fromJson(item as Map<String, dynamic>)).toList(growable: false),
    )
    ..register<InstallExtension>((json) => InstallExtension.fromJson(json! as Map<String, dynamic>))
    ..register<UpdateExtensionSettings>((json) => UpdateExtensionSettings.fromJson(json! as Map<String, dynamic>))
    ..register<SwitchExtension>((json) => SwitchExtension.fromJson(json! as Map<String, dynamic>))
    ..register<List<Extension>>(
      (json) => (json! as List<dynamic>)
          .map((item) => Extension.fromJson(item as Map<String, dynamic>))
          .toList(growable: false),
    )
    ..register<UpdateCheckExtensionResp>((json) => UpdateCheckExtensionResp.fromJson(json! as Map<String, dynamic>));
  return codecs;
}

void _bindGopeed(CapabilityRegistry registry, _ConfigStore configStore) {
  registry
    ..bind(GopeedMethods.triggerProtocolJob, (p) async {
      await api.triggerProtocolJob(p['protocol'] as String, p['name'] as String);
      return const RpcUnit();
    })
    ..bind(
      GopeedMethods.getMirrorCandidates,
      (p) => api.getMirrorCandidates(p['provider'] as String, p['url'] as String),
    )
    ..bind(GopeedMethods.resolve, api.resolve)
    ..bind(GopeedMethods.loadFiles, api.loadFiles)
    ..bind(GopeedMethods.loadSelection, api.loadSelection)
    ..bind(GopeedMethods.updateResolveOptions, api.updateResolveOptions)
    ..bind(GopeedMethods.releasePreview, (id) async {
      await api.releasePreview(id);
      return const RpcUnit();
    })
    ..bind(GopeedMethods.releaseResolve, (id) async {
      await api.releaseResolve(id);
      return const RpcUnit();
    })
    ..bind(GopeedMethods.createTask, api.createTask)
    ..bind(GopeedMethods.createTaskBatch, api.createTaskBatch)
    ..bind(GopeedMethods.patchTask, (params) async {
      await api.patchTask(params['id'] as String, PatchTask.fromJson(params['request'] as Map<String, dynamic>));
      return const RpcUnit();
    })
    ..bind(GopeedMethods.renameTask, (params) async {
      await api.renameTask(params['id'] as String, params['name'] as String);
      return const RpcUnit();
    })
    ..bind(
      GopeedMethods.getTasks,
      (statuses) => api.getTasks(statuses.map((name) => Status.values.byName(name)).toList(growable: false)),
    )
    ..bind(GopeedMethods.getTaskStatus, api.getTaskStatus)
    ..bind(GopeedMethods.getTaskStats, api.getTaskStats)
    ..bind(GopeedMethods.pauseTask, (id) async {
      await api.pauseTask(id);
      return const RpcUnit();
    })
    ..bind(GopeedMethods.continueTask, (id) async {
      await api.continueTask(id);
      return const RpcUnit();
    })
    ..bind(GopeedMethods.pauseTasks, (params) async {
      await api.pauseAllTasks(_optionalStringList(params['ids']));
      return const RpcUnit();
    })
    ..bind(GopeedMethods.continueTasks, (params) async {
      await api.continueAllTasks(_optionalStringList(params['ids']));
      return const RpcUnit();
    })
    ..bind(GopeedMethods.deleteTask, (params) async {
      await api.deleteTask(params['id'] as String, params['force'] as bool? ?? false);
      return const RpcUnit();
    })
    ..bind(GopeedMethods.deleteTasks, (params) async {
      await api.deleteTasks(_optionalStringList(params['ids']), params['force'] as bool? ?? false);
      return const RpcUnit();
    })
    ..bind(GopeedMethods.getConfig, (_) => configStore.get())
    ..bind(GopeedMethods.patchConfig, (config) async {
      await configStore.patch(config);
      return const RpcUnit();
    })
    ..bind(GopeedMethods.installExtension, api.installExtension)
    ..bind(GopeedMethods.getExtensions, (_) => api.getExtensions())
    ..bind(GopeedMethods.updateExtensionSettings, (params) async {
      await api.updateExtensionSettings(
        params['identity'] as String,
        UpdateExtensionSettings.fromJson(params['request'] as Map<String, dynamic>),
      );
      return const RpcUnit();
    })
    ..bind(GopeedMethods.switchExtension, (params) async {
      await api.switchExtension(
        params['identity'] as String,
        SwitchExtension.fromJson(params['request'] as Map<String, dynamic>),
      );
      return const RpcUnit();
    })
    ..bind(GopeedMethods.deleteExtension, (identity) async {
      await api.deleteExtension(identity);
      return const RpcUnit();
    })
    ..bind(GopeedMethods.checkExtensionUpdate, api.upgradeCheckExtension)
    ..bind(GopeedMethods.updateExtension, (identity) async {
      await api.updateExtension(identity);
      return const RpcUnit();
    })
    ..bind(GopeedMethods.testWebhook, (url) async {
      await api.testWebhook(url);
      return const RpcUnit();
    });
}

// Serialize local and child writes, including the entire read-modify-write for history.
class _ConfigStore {
  Future<void> _tail = Future<void>.value();

  Future<T> _run<T>(Future<T> Function() operation) {
    final result = _tail.then((_) => operation());
    _tail = result.then<void>((_) {}, onError: (Object _, StackTrace _) {});
    return result;
  }

  Future<DownloaderConfig> get() => _run(api.getConfig);

  Future<void> patch(Map<String, dynamic> changes) {
    final snapshot = configSnapshot(changes);
    return _run(() => api.patchConfig(snapshot));
  }

  Future<void> updateExtra(void Function(ExtraConfig) mutation) => _run(() async {
    final extra = (await api.getConfig()).extra;
    final before = configSnapshot(extra);
    mutation(extra);
    final changes = configDiff(before, configSnapshot(extra));
    if (changes.isNotEmpty) await api.patchConfig({'extra': changes});
  });

  Future<void> updateHistory(void Function(List<String>) mutation) => updateExtra((extra) {
    final history = List<String>.of(extra.createHistory);
    mutation(history);
    extra.createHistory = history;
  });

  Future<void> updateRecentDirectories(void Function(List<String>) mutation) => updateExtra((extra) {
    final directories = List<String>.of(extra.recentDownloadDirectories);
    mutation(directories);
    extra.recentDownloadDirectories = normalizeRecentDownloadDirectories(directories);
  });
}

void _bindStorage(CapabilityRegistry registry, _ConfigStore configStore) {
  registry
    ..bind(StorageMethods.getLastDeleteTaskKeep, (_) async => (await configStore.get()).extra.lastDeleteTaskKeep)
    ..bind(StorageMethods.saveLastDeleteTaskKeep, (keepFiles) async {
      await configStore.updateExtra((extra) => extra.lastDeleteTaskKeep = keepFiles);
      return const RpcUnit();
    })
    ..bind(StorageMethods.getCreateHistory, (_) async {
      final config = await configStore.get();
      return config.extra.createHistory;
    })
    ..bind(StorageMethods.saveCreateHistory, (urls) async {
      await configStore.updateHistory((history) {
        for (final url in urls) {
          history.remove(url);
          history.insert(0, url);
          if (history.length > 64) history.removeLast();
        }
      });
      return const RpcUnit();
    })
    ..bind(StorageMethods.removeCreateHistory, (url) async {
      await configStore.updateHistory((history) => history.remove(url));
      return const RpcUnit();
    })
    ..bind(StorageMethods.clearCreateHistory, (_) async {
      await configStore.updateHistory((history) => history.clear());
      return const RpcUnit();
    })
    ..bind(
      StorageMethods.getRecentDownloadDirectories,
      (_) async => (await configStore.get()).extra.recentDownloadDirectories,
    )
    ..bind(StorageMethods.saveRecentDownloadDirectory, (directory) async {
      await configStore.updateRecentDirectories((directories) => directories.insert(0, directory));
      return const RpcUnit();
    });
}

List<String>? _optionalStringList(Object? value) {
  if (value == null) return null;
  return (value as List<dynamic>).map((item) => item.toString()).toList(growable: false);
}
