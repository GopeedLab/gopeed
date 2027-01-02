import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../api/config_patch.dart';
import '../../../api/model/downloader_config.dart';
import '../../../app/application/app_runtime_controller.dart';
import '../../../core/capabilities/app_capabilities.dart';

final settingsControllerProvider = AsyncNotifierProvider.autoDispose<SettingsController, SettingsState>(
  SettingsController.new,
);

class SettingsState {
  const SettingsState({required this.config, this.saving = false});

  final DownloaderConfig config;
  final bool saving;

  SettingsState copyWith({DownloaderConfig? config, bool? saving}) {
    return SettingsState(config: config ?? this.config, saving: saving ?? this.saving);
  }
}

class SettingsSaveResult {
  const SettingsSaveResult({required this.btRestartRequired});

  final bool btRestartRequired;
}

class SettingsController extends AsyncNotifier<SettingsState> {
  Future<void> _saveTail = Future<void>.value();
  late Map<String, dynamic> _baseline;

  Map<String, dynamic> _editable(DownloaderConfig config) {
    final json = configSnapshot(config)..remove('api');
    final extra = json['extra'] as Map<String, dynamic>;
    for (final key in [
      'windowState',
      'bookmarks',
      'createHistory',
      'recentDownloadDirectories',
      'lastDeleteTaskKeep',
      'runAsMenubarApp',
      'deviceId',
    ]) {
      extra.remove(key);
    }
    for (final protocol in (json['protocolConfig'] as Map).values) {
      (protocol as Map).remove('state');
    }
    return json;
  }

  int _saveRevision = 0;

  @override
  Future<SettingsState> build() async {
    await ref.read(appRuntimeControllerProvider.future);
    final config = await ref.read(gopeedServiceProvider).getConfig();
    _baseline = _editable(config);
    return SettingsState(config: config);
  }

  Future<void> reload({bool showLoading = true}) async {
    if (showLoading) state = const AsyncValue.loading();
    // A tracker refresh must never change the baseline of a queued editor save.
    final revision = _saveRevision;
    await _saveTail;
    if (!ref.mounted || revision != _saveRevision) return;
    final config = await ref.read(gopeedServiceProvider).getConfig();
    if (!ref.mounted || revision != _saveRevision) return;
    _baseline = _editable(config);
    state = AsyncValue.data(SettingsState(config: config));
  }

  Future<SettingsSaveResult> save(DownloaderConfig config) {
    final snapshot = DownloaderConfig.fromJson(configSnapshot(config));
    final revision = ++_saveRevision;
    state = AsyncValue.data(SettingsState(config: config, saving: true));
    final keepAlive = ref.keepAlive();
    final result = _saveTail.then((_) => _save(snapshot, revision)).whenComplete(keepAlive.close);
    // A failed save must not prevent subsequent edits or retries from running.
    _saveTail = result.then((_) {}, onError: (Object _, StackTrace _) {});
    return result;
  }

  Future<SettingsSaveResult> _save(DownloaderConfig config, int revision) async {
    try {
      final service = ref.read(gopeedServiceProvider);
      final latest = await service.getConfig();
      final previousBt = (
        latest.protocolConfig.bt.listenPort,
        latest.protocolConfig.bt.disableDht,
        latest.protocolConfig.bt.disablePex,
      );
      // Compare inside the queue so a rapid revert undoes the preceding save.
      // Keep the baseline in the same coordinates as the open editor.
      final draft = _editable(config);
      final patch = configDiff(_baseline, draft);
      if (patch.isNotEmpty) await service.patchConfig(patch);
      _baseline = draft;
      final saved = patch.isEmpty ? latest : await service.getConfig();
      if (ref.mounted) {
        ref.read(appRuntimeControllerProvider.notifier).replaceDownloaderConfig(saved);
        if (revision == _saveRevision) {
          config.api = saved.api;
          config.protocolConfig.bt.state = saved.protocolConfig.bt.state;
          state = AsyncValue.data(SettingsState(config: config));
        }
      }
      final savedBt = (
        saved.protocolConfig.bt.listenPort,
        saved.protocolConfig.bt.disableDht,
        saved.protocolConfig.bt.disablePex,
      );
      return SettingsSaveResult(btRestartRequired: previousBt != savedBt);
    } finally {
      if (ref.mounted && revision == _saveRevision && state.value?.saving == true) {
        state = AsyncValue.data(state.requireValue.copyWith(saving: false));
      }
    }
  }

  Future<void> testWebhook(String url) async {
    await ref.read(gopeedServiceProvider).testWebhook(url);
  }
}
